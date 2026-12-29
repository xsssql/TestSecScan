<!--
  文件名: ReplayModule.vue
  功能: 重放模块主组件 - 左侧树形框 + 主结构
  说明: 这是重放模块的主入口文件，负责：
    1. 左侧侧边栏（分组树形列表、搜索、新建分组/数据包）
    2. 主内容区框架（根据数据包类型切换显示 HTTP/WebSocket/SSE 子组件）
    3. 右键菜单（分组/数据包）
    4. 公共数据管理（分组、数据包的增删改查、持久化存储）
    5. 侧边栏宽度拖拽
    6. 状态栏
  修复记录：
    9. 侧边栏与编辑器之间添加宽度拖拽条 → 使用 rootRef 计算相对坐标
   10. 复制数据包时 IdeTraffic 重复导致双选 → duplicatePacket 强制重新生成
-->
<template>
  <div class="replay-root" @click.capture="closeAllMenus" @keydown.ctrl.f.prevent="onCtrlF" @contextmenu.prevent="showPluginCtxMenu($event)" ref="rootRef">

    <!-- ══════════════ 左侧侧边栏 ══════════════ -->
    <!--
      BUG-9 修复：侧边栏宽度由 sidebarWidth 控制，通过 :style 动态绑定 flex-basis。
      折叠状态下不应用宽度限制，由 CSS 类控制。
    -->
    <div class="replay-sidebar"
         :class="{ 'sidebar-collapsed': sidebarCollapsed }"
         :style="sidebarCollapsed ? {} : { flex: `0 0 ${sidebarWidth}px`, minWidth: '120px', maxWidth: '480px' }">
      <div class="sidebar-header">

        <span v-if="!sidebarCollapsed" class="sidebar-title">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/>
            <polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/>
          </svg>
          {{ $t('Replay.ModuleTitle') }}
        </span>
        <div class="sidebar-actions" v-if="!sidebarCollapsed">
          <!-- 新建分组按钮 -->
          <button class="sidebar-btn" @click.stop="addGroup()" :title="$t('common.newGroup')">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>
              <line x1="12" y1="11" x2="12" y2="17"/><line x1="9" y1="14" x2="15" y2="14"/>
            </svg>
          </button>
          <!-- 新建请求包下拉菜单按钮 -->
          <div class="sidebar-add-menu-wrap">
            <button class="sidebar-btn sidebar-btn-add"
                    @click.stop="showAddMenu($event)"
                    :title="$t('Replay.Action.NewEllipsis')">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none"
                   stroke="currentColor" stroke-width="2">
                <line x1="12" y1="5" x2="12" y2="19"/>
                <line x1="5" y1="12" x2="19" y2="12"/>
              </svg>
            </button>
            <!-- 下拉菜单（teleport 到 body 避免被 overflow 裁切） -->
            <teleport to="body">
              <div v-if="addMenuVisible" class="sidebar-add-dropdown" :style="{ top: addMenuPos.top + 'px', left: addMenuPos.left + 'px' }" @click.stop>
              <div class="add-dropdown-item" @click="addPacketToCurrentGroupTyped('http'); addMenuVisible=false">
                <span class="type-dot dot-http">H</span> {{ $t('Replay.Type.Http') }}
              </div>
              <div class="add-dropdown-item" @click="addPacketToCurrentGroupTyped('websocket'); addMenuVisible=false">
                <span class="type-dot dot-ws">W</span> WebSocket
              </div>
              <div class="add-dropdown-item" @click="addPacketToCurrentGroupTyped('sse'); addMenuVisible=false">
                <span class="type-dot dot-sse">S</span> {{ $t('Replay.Type.Sse') }}
              </div>
            </div>
            </teleport>
          </div>
          <!-- 保存全部按钮 -->
          <button class="sidebar-btn" @click.stop="saveAllToStorage()" :title="$t('common.saveAll')">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/>
              <polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/>
            </svg>
          </button>
        </div>
        <!-- 侧边栏折叠/展开按钮 -->
        <button class="sidebar-toggle" @click.stop="sidebarCollapsed = !sidebarCollapsed">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline :points="sidebarCollapsed ? '9 18 15 12 9 6' : '15 18 9 12 15 6'"/>
          </svg>
        </button>
      </div>

      <!-- 侧边栏主体（搜索 + 分组树形列表） -->
      <div v-if="!sidebarCollapsed" class="sidebar-body">
        <!-- 搜索框 -->
        <div class="sidebar-search">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
          </svg>
          <input v-model="searchText" :placeholder="$t('common.Ph.search')" class="sidebar-search-input" @click.stop />
        </div>

        <!-- 分组列表（空白处右键：导入 / 导出全部，2026-12-26） -->
        <div class="group-list" @contextmenu.prevent.stop="showBlankCtxMenu($event)">
          <div v-for="(group, gIdx) in filteredGroups" :key="group.IdeTraffic"
               class="group-item"
               draggable="true"
               @dragstart="onDragStart($event, 'group', group)"
               @dragover.prevent
               @drop="onDrop($event, 'group', group)">
            <!-- 分组标题行 -->
            <div
                class="group-header"
                :class="{ 'group-header-active': activeGroupId === group.IdeTraffic,
                          'group-header-selected': isGroupSelected(group) }"
                @click.stop="onGroupHeaderClick($event, group)"
                @contextmenu.prevent.stop="showGroupCtxMenu($event, group)"
            >
              <svg class="group-arrow" :class="{ 'arrow-open': group.expanded }"
                   width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                <polyline points="9 18 15 12 9 6"/>
              </svg>
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="flex-shrink:0;color:#f9a825">
                <path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>
              </svg>
              <span v-if="!group.editing" class="group-name">{{ groupDisplayName(group) }}</span>
              <input
                  v-else
                  :ref="el => { if(el) groupInputRefs[group.IdeTraffic] = el }"
                  v-model="group.name"
                  class="group-name-input"
                  @click.stop @mousedown.stop @keydown.stop
                  @keyup.enter.stop="finishGroupEdit(group)"
                  @keyup.escape.stop="group.editing = false"
                  @blur="finishGroupEdit(group)"
              />
              <span class="group-count">{{ group.packets.length }}</span>
            </div>
            <!-- 数据包列表（展开动画） -->
            <transition name="slide-down">
              <div v-show="group.expanded" class="packet-list">
                <div v-for="(pkt, pIdx) in group.packets" :key="pkt.IdeTraffic"
                     class="packet-item"
                     :class="{
           'packet-active':       activePacketId === pkt.IdeTraffic,
           'packet-selected':     isPacketSelected(pkt),
           'packet-has-response': !!pkt.responseText,
           'packet-error':        pkt.status === 'error'
         }"
                     draggable="true"
                     @dragstart.stop="onDragStart($event, 'packet', pkt, group)"
                     @dragover.prevent
                     @drop.stop="onDrop($event, 'packet', pkt, group)"
                     @click.stop="onPacketClick($event, pkt)"
                     @contextmenu.prevent.stop="showPacketCtxMenu($event, pkt, group)">

      <span class="packet-method-badge"
            :class="pkt.packetType === 'websocket' ? 'method-ws'
              : pkt.packetType === 'sse'       ? 'method-sse'
              : 'method-' + (pkt.method||'GET').toLowerCase()">
        {{ pkt.packetType === 'websocket' ? 'WS'
          : pkt.packetType === 'sse'       ? 'SSE'
              : (pkt.method || 'GET') }}
      </span>

                  <!-- 复用连接序号（2026-12-22）：按右键「标记为复用连接」的先后顺序编号 -->
                  <span v-if="reuseNoOf(pkt)" class="packet-reuse-no"
                        :title="$t('Replay.Reuse.SeqTip', { n: reuseNoOf(pkt) })">{{ reuseNoOf(pkt) }}</span>

                  <span v-if="!pkt.editing" class="packet-name" :title="pkt.name">{{ pkt.name }}</span>
                  <input
                      v-else
                      :ref="el => { if(el) packetInputRefs[pkt.IdeTraffic] = el }"
                      v-model="pkt.name"
                      class="packet-name-edit-input"
                      @click.stop @mousedown.stop @keydown.stop
                      @keyup.enter.stop="finishPacketEdit(pkt)"
                      @keyup.escape.stop="pkt.editing = false"
                      @blur="finishPacketEdit(pkt)"
                  />
                  <!-- 发送序号徽章（2026-10-28）：每点一次「发送」本包就是一个新的唯一实例 -->
                  <span v-if="!pkt.editing && pkt.sendNo" class="packet-send-no"
                        :title="$t('Replay.Field.SendNo', { n: pkt.sendNo })">#{{ pkt.sendNo }}</span>
                  <span v-if="!pkt.editing && pkt.lastStatus" class="packet-status" :class="statusClass(pkt.lastStatus)">{{ pkt.lastStatus }}</span>
                </div>
                <div v-if="group.packets.length === 0" class="packet-empty">{{ $t('Replay.Empty.NoRequests') }}</div>
              </div>
            </transition>
          </div>
          <!-- 空状态提示 -->
          <div v-if="groups.length === 0" class="sidebar-empty">
            <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" style="opacity:.25">
              <polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/>
              <polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/>
            </svg>
            <p>{{ $t('Replay.Empty.NoPackets') }}</p>
            <button class="btn-add-first" @click.stop="addGroup()">{{ $t('common.newGroup') }}</button>
          </div>
        </div>
      </div>
    </div>

    <!--
      BUG-9 新增：侧边栏与主内容区之间的可拖拽宽度分割条
    -->
    <div
        v-if="!sidebarCollapsed"
        class="sidebar-resize-bar"
        @mousedown.prevent="startSidebarDrag"
        :title="$t('Replay.Hint.DragSidebarWidth')"
    ></div>

    <!-- ══════════════ 主内容区 ══════════════ -->
    <div class="replay-main" tabindex="0" @keydown.ctrl.f.prevent="onCtrlF">
      <!-- 空状态提示 -->
      <div v-if="!activePacket" class="replay-empty">
        <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1" style="opacity:.15">
          <polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/>
          <polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/>
        </svg>
        <p>{{ $t('Replay.Empty.PickPacket') }}</p>
      </div>

      <template v-else>
        <!-- 根据数据包类型显示对应的子组件 -->

        <!-- HTTP 请求子组件 -->
        <ReplayHTTP
            v-show="activePacket.packetType === 'http' || !activePacket.packetType"
            ref="httpRef"
            :activePacket="activePacket"
            :activePacketId="activePacketId"
            :activeGroup="activeGroup"
            :groups="groups"
            :reuseOrder="reuseOrder"
            :reuseFixConnClose="reuseFixConnClose"
            :reuseAutoContentLen="reuseAutoContentLen"
            :GConfig="GConfig"
            @save-current-packet="saveCurrentPacket"
            @save-all="saveAllToStorage"
            @close-all-menus="closeAllMenus"
            @duplicate-packet="duplicateActivePacket"
            @select-packet="selectPacket"
            @open-ws-session="openWsSessionFromHttp"
            @toggle-reuse-setting="onToggleReuseSetting"
        />

        <!-- WebSocket 子组件 -->
        <ReplayWebSocket
            v-show="activePacket.packetType === 'websocket'"
            ref="wsRef"
            :activePacket="activePacket"
            :activePacketId="activePacketId"
            :GConfig="GConfig"
            @save-current-packet="saveCurrentPacket"
            @save-all="saveAllToStorage"
        />

        <!-- SSE 事件流子组件 -->
        <ReplaySSE
            v-show="activePacket.packetType === 'sse'"
            ref="sseRef"
            :activePacket="activePacket"
            :activePacketId="activePacketId"
            :GConfig="GConfig"
            @save-current-packet="saveCurrentPacket"
            @save-all="saveAllToStorage"
        />

        <!-- 状态栏（2026-11-28 用户口径：状态/耗时/响应/最后发送四项常显，未发送前用「—」占位） -->
        <div class="replay-statusbar">
          <span>{{ $t('TaskList.Page.Filter.Status') }} <b :class="statusClass(activePacket.lastStatus)">{{ activePacket.lastStatus || '—' }}</b></span>
          <span>{{ $t('Replay.Field.Elapsed') }} <b :style="activePacket.lastElapsed ? '' : 'color:#adb5bd;font-weight:400'">{{ activePacket.lastElapsed ? activePacket.lastElapsed + 'ms' : '—' }}</b></span>
          <span>响应: {{ activePacket.lastResponseSize ? formatSize(activePacket.lastResponseSize) : '—' }}</span>
          <!-- 本包本侧编码（2026-11-28 从「请求内容/响应内容」tab 旁迁入状态栏）：
               请求/响应各一枚，点击改这一侧的解码编码（优先级高于「设置>页面编码」）；
               弹层空间不足会自动上浮，不会被窗口底部截断。状态/方法来自 ReplayHTTP（httpRef）。 -->
          <template v-if="!activePacket.packetType || activePacket.packetType === 'http'">
            <span class="replay-statusbar-charset">
              {{ $t('common.charsetSideRequest') }}
              <CharsetBadge
                  :charset="httpRef?.reqCharsetShown || ''"
                  :value="activePacket?.requestCharset || 'Auto'"
                  editable :options="httpRef?.encodingGroups || []"
                  :title="$t('common.charsetTipRequest')"
                  @change="httpRef?.onPickCharset('request', $event)" />
            </span>
            <span class="replay-statusbar-charset">
              {{ $t('common.charsetSideResponse') }}
              <CharsetBadge
                  :charset="httpRef?.resCharsetShown || ''"
                  :value="activePacket?.responseCharset || 'Auto'"
                  editable :options="httpRef?.encodingGroups || []"
                  :title="$t('common.charsetTipResponse')"
                  @change="httpRef?.onPickCharset('response', $event)" />
            </span>
          </template>
          <span v-if="activePacket.lastSentAt" style="margin-left:auto;">最后发送: {{ activePacket.lastSentAt }}</span>
        </div>
      </template>
    </div>

    <!-- 分组右键菜单 -->
    <div v-if="groupCtx.show" class="ctx-menu" :style="{ top:groupCtx.y+'px', left:groupCtx.x+'px' }" @click.stop v-ctx-fit>
      <div class="ctx-item" @click="addPacketToGroup(groupCtx.group); groupCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>{{ $t('Replay.Action.AddPacket') }}
      </div>
      <div class="ctx-item" @click="renameGroup(groupCtx.group); groupCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>{{ $t('Enc.Action.RenameGroup') }}
      </div>
      <!-- 导入 / 导出（2026-12-26）：按当前多选导出；导入的数据包追加到本分组 -->
      <div class="ctx-sep"></div>
      <div class="ctx-item" @click="importFromFile({ group: groupCtx.group }); groupCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>{{ $t('Replay.Action.ImportToGroup') }}
      </div>
      <div class="ctx-item" @click="exportSelection(); groupCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>{{ $t('Replay.Action.ExportSelected') }}
      </div>
      <div class="ctx-sep"></div>
      <div class="ctx-item ctx-danger" @click="deleteGroup(groupCtx.group); groupCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>{{ $t('Enc.Action.DeleteGroup') }}
      </div>
    </div>

    <!-- 树形框空白处右键（2026-12-26）：导出全部（含分组结构）/ 导入（按原结构还原） -->
    <div v-if="blankCtx.show" class="ctx-menu" :style="{ top:blankCtx.y+'px', left:blankCtx.x+'px' }" @click.stop v-ctx-fit>
      <div class="ctx-item" @click="importFromFile({}); blankCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>{{ $t('Replay.Action.Import') }}
      </div>
      <div class="ctx-item" @click="exportSelection(); blankCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>{{ $t('Replay.Action.ExportAll') }}
      </div>
      <div class="ctx-sep"></div>
      <div class="ctx-item" @click="addGroup(); blankCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/><line x1="12" y1="11" x2="12" y2="17"/><line x1="9" y1="14" x2="15" y2="14"/></svg>{{ $t('common.newGroup') }}
      </div>
    </div>

    <!-- 数据包右键菜单 -->
    <div v-if="packetCtx.show" class="ctx-menu" :style="{ top:packetCtx.y+'px', left:packetCtx.x+'px' }" @click.stop v-ctx-fit>
      <div class="ctx-item ctx-has-sub">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/>
            <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/>
          </svg>{{ $t('Replay.Action.MoveToGroup') }}
        <div class="ctx-submenu">
          <div v-for="g in groups"
               :key="g.IdeTraffic"
               class="ctx-item"
               :class="{ 'ctx-item-disabled': g.IdeTraffic === packetCtx.group.IdeTraffic }"
               @click="movePacketToGroup(packetCtx.packet, packetCtx.group, g)">
            {{ groupDisplayName(g) }} {{ g.IdeTraffic === packetCtx.group.IdeTraffic ? $t('Replay.Label.Current') : '' }}
          </div>
        </div>
      </div>

      <div class="ctx-item" @click="duplicatePacket(packetCtx.packet,packetCtx.group); packetCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>{{ $t('Replay.Action.CopyPacket') }}
      </div>
      <div class="ctx-item" @click="renamePacket(packetCtx.packet); packetCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>{{ $t('common.rename') }}
      </div>
      <!-- 复用连接标记（2026-12-22）：按右键点击顺序编号，发送时按标记顺序走同一个 TCP 连接 -->
      <div class="ctx-item" :class="{ 'is-disabled': !isHttpPacket(packetCtx.packet) }"
           @click="toggleReuseMark(packetCtx.packet)">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>
          <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>
        </svg>
        {{ reuseNoOf(packetCtx.packet) ? $t('Replay.Reuse.Unmark') : $t('Replay.Reuse.Mark') }}
        <span v-if="reuseNoOf(packetCtx.packet)" class="ctx-key">{{ reuseNoOf(packetCtx.packet) }}</span>
      </div>
      <!-- 复用连接发送时的自动修正（2026-12-28）：默认两个都勾选。仅作用于复用连接发送的字节 -->
      <div class="ctx-item ctx-has-sub">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>
          <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>
        </svg>{{ $t('Replay.Reuse.Settings') }}
        <div class="ctx-submenu">
          <div class="ctx-item ctx-check-item" @click.stop="toggleReuseFixConnClose()">
            <svg class="ctx-check-icon" :class="{ 'ctx-check-on': reuseFixConnClose }" width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="10" cy="10" r="7.5"/><path v-if="reuseFixConnClose" d="M6.3 10.2 8.9 12.8 13.7 7.6"/></svg>
            {{ $t('Replay.Reuse.AutoFixConnClose') }}
          </div>
          <div class="ctx-item ctx-check-item" @click.stop="toggleReuseAutoContentLen()">
            <svg class="ctx-check-icon" :class="{ 'ctx-check-on': reuseAutoContentLen }" width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="10" cy="10" r="7.5"/><path v-if="reuseAutoContentLen" d="M6.3 10.2 8.9 12.8 13.7 7.6"/></svg>
            {{ $t('Replay.Reuse.AutoContentLength') }}
          </div>
        </div>
      </div>
      <div class="ctx-item" v-if="reuseOrder.length > 0" @click="sendReuseFromCtx">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/>
        </svg>
        {{ $t('Replay.Reuse.SendCtx', { n: reuseOrder.length }) }}
      </div>
      <div class="ctx-item" v-if="reuseOrder.length > 0" @click="clearReuseMarks(); packetCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
        </svg>
        {{ $t('Replay.Reuse.ClearAll') }}
      </div>
      <!-- 导入 / 导出（2026-12-26）：导出按当前多选；导入的数据包插入到本包之后 -->
      <div class="ctx-sep"></div>
      <div class="ctx-item" @click="importFromFile({ group: packetCtx.group, after: packetCtx.packet }); packetCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>{{ $t('Replay.Action.ImportAfter') }}
      </div>
      <div class="ctx-item" @click="exportSelection(); packetCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>{{ $t('Replay.Action.ExportSelected') }}
      </div>
      <div class="ctx-sep"></div>
      <div class="ctx-item" @click="clearResponse(packetCtx.packet); packetCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>{{ $t('Replay.Action.ClearResponse') }}
      </div>
      <div class="ctx-sep"></div>
      <div class="ctx-item ctx-danger" @click="deletePacket(packetCtx.packet,packetCtx.group); packetCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>{{ $t('Replay.Action.DeletePacket') }}
      </div>
    </div>

    <!-- 插件右键菜单扩展点（replayList）：重放模块空白处右键可触发插件菜单 -->
    <PluginContextMenu
        :visible="pluginCtx.visible"
        :x="pluginCtx.x"
        :y="pluginCtx.y"
        target="replayList"
        :context="{}"
        @close="pluginCtx.visible = false"
    />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
/**
 * ReplayModule.vue - 重放模块主组件
 *
 * 职责：
 *   - 管理左侧树形侧边栏（分组 + 数据包列表）
 *   - 管理公共数据状态（groups、activePacketId、activeGroupId）
 *   - 持久化存储（localStorage）
 *   - 接收外部数据包（流量表格「发送到重放模块」）
 *   - 右键菜单（分组/数据包的增删改查）
 *   - 根据数据包类型分发到对应子组件（HTTP/WebSocket/SSE）
 *
 * 子组件：
 *   - ReplayHTTP.vue      → HTTP 请求编辑/发送/响应
 *   - ReplayWebSocket.vue → WebSocket 连接/消息收发
 *   - ReplaySSE.vue       → SSE 事件流连接/接收
 */
import {ref, reactive, computed, watch, nextTick, onMounted, onBeforeUnmount, onUnmounted, isReactive} from 'vue'
import PluginContextMenu from '@/plugin/PluginContextMenu.vue'

// 插件右键菜单扩展点（replayList）：悬浮菜单状态与打开逻辑
const pluginCtx = reactive({ visible: false, x: 0, y: 0 })
function showPluginCtxMenu(e: MouseEvent): void {
  pluginCtx.visible = true
  pluginCtx.x = e.clientX
  pluginCtx.y = e.clientY
}

import ReplayHTTP from '@/components/subcomponent/Replay/ReplayHTTP.vue'
import CharsetBadge from '@/components/common/CharsetBadge.vue'
import ReplayWebSocket from '@/components/subcomponent/Replay/ReplayWebSocket.vue'
import ReplaySSE from '@/components/subcomponent/Replay/ReplaySSE.vue'
import { eventBus } from '@/components/js/utils/eventBus'
import tcpBus from "@/components/js/utils/tcpBus";
import {latin1ToBytes} from "@/components/js/useHttpEditor";
import {base64ToUtf8, buildRawHttpRequest, safeParseMessage, uint8ArrayToBase64} from "@/components/js/tools";
import {writeFileDirect} from "@/components/js/fileOperations";
import { normalizeReplayPacket, decodeMaybeBase64Text } from '@/components/js/utils/replayPacketText';
import { normalizeConnectHost } from '@/components/js/utils/bruteForce/bruteTemplate.ts'
import {$alert} from "@/components/js/utils/alert";

// ── 定义组件属性 ──
const props = defineProps({
  incomingPacket: { type: Object as any, default: null }, // 外部传入的初始数据包
  /**
   * 本模块当前是否在界面上可见（App 用 v-show 常驻挂载，2026-10-20）。
   * 从其它模块右键「发送到重放模块」时本页通常隐藏，CodeMirror 在隐藏容器里
   * 创建/赋值量不到尺寸 → 切回来请求框是空白，必须手动切一次响应再切回来。
   * 变为可见时让子组件重新灌值 + refresh。
   */
  active: { type: Boolean, default: true },
})

// 模块重新可见 → 刷新编辑器布局与内容（见上方 active 说明）
watch(
    () => props.active,
    (v) => {
      if (!v) return
      nextTick(() => httpRef.value?.refreshEditors?.())
    },
    { immediate: true },
)

// ── 定义组件事件 ──
const emit = defineEmits<{ (e:'close'):void }>() // 关闭组件事件

// ── 常量与配置 ──
const STORAGE_KEY = 'replay_module_data_v2' // 本地存储的 Key 键名

// ── UI 与交互状态 ──
const sidebarCollapsed = ref<boolean>(false)     // 侧边栏是否折叠
const sidebarWidth     = ref<number>(220)       // 侧边栏当前宽度（像素）【BUG-9 新增】
const searchText       = ref<string>('')        // 侧边栏搜索关键字
const groups           = ref<any[]>([])        // 所有分组及其请求包数据
const activePacketId   = ref<any>(null)      // 当前选中的请求包 ID (IdeTraffic)
const activeGroupId    = ref<any>(null)      // 当前活动的分组 ID
// 复用连接标记顺序（2026-12-22）：存 IdeTraffic，数组顺序 = 用户右键标记的先后顺序。
// 会话态（不落盘）；发送时按此顺序在同一 TCP 连接上依次发送。
const reuseOrder       = ref<string[]>([])

// ── 复用连接发送时的自动修正（2026-12-28）──
// 右键菜单「复用连接设置」的两个勾选项；默认均为勾选。只影响复用连接发送用的字节，
// 不改用户保存的报文本身（发送前在 ReplayHTTP 里临时修补）。
//   reuseFixConnClose     把请求头里的 Connection: close 改成 keep-alive —— 否则发完第一个包
//                         连接就断，同连接后续包/附加响应收不到（走私验证的关键）。
//   reuseAutoContentLen   按 header 后的实际 body 长度重算 Content-Length —— 用户改了 body
//                         忘改 CL 时，网关按 CL 截断/等待会错位。
const REUSE_FIX_CONN_CLOSE_KEY = 'replay.reuse.fixConnectionClose'
const REUSE_AUTO_CONTENT_LEN_KEY = 'replay.reuse.autoContentLength'
function readStoredBool(key: string, fallback: boolean): boolean {
  try {
    const v = window.localStorage.getItem(key)
    return v === null ? fallback : v === '1'
  } catch { return fallback }
}
function writeStoredBool(key: string, value: boolean): void {
  try { window.localStorage.setItem(key, value ? '1' : '0') } catch { /* 隐私模式忽略 */ }
}
const reuseFixConnClose   = ref<boolean>(readStoredBool(REUSE_FIX_CONN_CLOSE_KEY, true))
const reuseAutoContentLen = ref<boolean>(readStoredBool(REUSE_AUTO_CONTENT_LEN_KEY, true))
function toggleReuseFixConnClose(): void {
  reuseFixConnClose.value = !reuseFixConnClose.value
  writeStoredBool(REUSE_FIX_CONN_CLOSE_KEY, reuseFixConnClose.value)
}
function toggleReuseAutoContentLen(): void {
  reuseAutoContentLen.value = !reuseAutoContentLen.value
  writeStoredBool(REUSE_AUTO_CONTENT_LEN_KEY, reuseAutoContentLen.value)
}
/** 编辑器右键（ReplayHTTP）的「发送设置」子菜单切换开关：按 key 转发到全局开关 */
function onToggleReuseSetting(key: string): void {
  if (key === 'connClose') toggleReuseFixConnClose()
  else if (key === 'contentLength') toggleReuseAutoContentLen()
}

// ── 子组件引用 ──
const httpRef = ref<any>(null)   // HTTP 子组件引用
const wsRef   = ref<any>(null)   // WebSocket 子组件引用
const sseRef  = ref<any>(null)   // SSE 子组件引用

// ── 引用与实例管理 ──
const groupInputRefs  = {} as any         // 分组重命名 input 引用映射
const packetInputRefs = {} as any          // 数据包重命名 input 引用映射
const rootRef         = ref<HTMLElement|null>(null)   // 组件根元素引用【BUG-9】

// ── 弹出菜单状态 ──
const groupCtx  = reactive<{show:boolean,x:number,y:number,group:any}>({ show:false, x:0, y:0, group:null })
const packetCtx = reactive<{show:boolean,x:number,y:number,packet:any,group:any}>({ show:false, x:0, y:0, packet:null, group:null })
const blankCtx  = reactive<{show:boolean,x:number,y:number}>({ show:false, x:0, y:0 })

// ── 多选状态（2026-12-26：配合右键「导入 / 导出」）──
// 存 IdeTraffic；Shift 点选 = 从锚点到当前的连续区间，Ctrl 点选 = 单个加/减。
// 会话态（不落盘）。没有任何选中时，「导出」退化为整棵树全部导出。
const selPackets   = ref<string[]>([])
const selGroups    = ref<string[]>([])
const selAnchor    = ref<string|null>(null)   // 最近一次普通点选 / 右键的数据包（Shift 区间起点）

const addMenuVisible = ref<boolean>(false)
const addMenuPos = reactive<{top:number,left:number}>({ top: 0, left: 0 })
// 使用单个 JSON 文件保存此模块的所有分组数据数组。
const REPLAY_FILE = 'replay_groups.json'

// 保存取消订阅函数，组件销毁时调用
let unsubscribeTcp:any = null;
//全局配置
const GConfig = reactive<any>({
  ScanNodeArr:[],// 扫描引擎节点数据
  selectedNode:'',
  proxyUrl: '',
  timeoutMs: 30000,
  PageEncoding: 'Auto',
})

//记录正在拖拽的元素信息
const dragInfo = reactive<{type:any,sourceId:any,sourceGroupId:any}>({
  type: null,      // 'group' 或 'packet'
  sourceId: null,  // 拖拽源的 IdeTraffic
  sourceGroupId: null // 如果是 packet，记录它原本的分组
})

// ── 计算属性 ──

/** 获取包含当前活动数据包的分组对象 */
const activeGroup = computed<any>(() => {
  if (!activePacketId.value) return null
  return groups.value.find(g => g.packets.some(p => p.IdeTraffic === activePacketId.value)) || null
})

/** 获取当前活动数据包对象 */
const activePacket = computed<any>(() => {
  if (!activePacketId.value) return null
  for (const g of groups.value) {
    const p = g.packets.find(p => p.IdeTraffic === activePacketId.value)
    if (p) return p
  }

  return null
})

/** 根据搜索关键字过滤分组列表（支持按包名和目标主机搜索） */
const filteredGroups = computed<any>(() => {
  if (!searchText.value) return groups.value
  const q = searchText.value.toLowerCase()
  return groups.value
      .map(g => ({
        ...g,
        packets: g.packets.filter(p =>
            p.name.toLowerCase().includes(q) ||
            (p.targetHost||'').toLowerCase().includes(q)
        )
      }))
      .filter(g => g.packets.length > 0 || g.name.toLowerCase().includes(q))
})

// ── 工具函数 ──

// 开始拖拽
function onDragStart(e: DragEvent, type: string, item: any, group: any = null) {
  dragInfo.type = type;
  dragInfo.sourceId = item.IdeTraffic;
  dragInfo.sourceGroupId = group ? group.IdeTraffic : null;

  // 设置拖拽视觉效果
  e.dataTransfer!.effectAllowed = 'move';
  e.dataTransfer!.setData('text/plain', item.IdeTraffic);
}

//实现右键移动函数
function movePacketToGroup(pkt: any, fromGroup: any, toGroup: any) {
  if (!pkt || !fromGroup || !toGroup) return;
  if (fromGroup.IdeTraffic === toGroup.IdeTraffic) return;

  const idx: number = fromGroup.packets.findIndex((p: any) => p.IdeTraffic === pkt.IdeTraffic);
  if (idx !== -1) {
    const [item] = fromGroup.packets.splice(idx, 1);
    toGroup.packets.push(item);
    toGroup.expanded = true;
    saveAllToStorage();
  }
  // 关键：移动完成后关闭主菜单
  packetCtx.show = false;
}

// 放置逻辑
function onDrop(e: DragEvent, targetType: string, targetItem: any, targetGroup: any = null) {
  const { type, sourceId, sourceGroupId } = dragInfo;

  // 情况 A：移动分组顺序
  if (type === 'group' && targetType === 'group') {
    const fromIdx: number = groups.value.findIndex((g: any) => g.IdeTraffic === sourceId);
    const toIdx: number = groups.value.findIndex((g: any) => g.IdeTraffic === targetItem.IdeTraffic);
    if (fromIdx !== toIdx) {
      const [movedItem] = groups.value.splice(fromIdx, 1);
      groups.value.splice(toIdx, 0, movedItem);
    }
  }

  // 情况 B：移动数据包（跨分组移动或组内排序）
  if (type === 'packet') {
    // 找到源分组和目标分组
    const fromGroup: any = groups.value.find((g: any) => g.IdeTraffic === sourceGroupId);
    // 如果 targetType 是 packet，目标组是 targetGroup；如果是 group，目标组就是 targetItem 本身
    const toGroup: any = targetType === 'packet' ? targetGroup : targetItem;

    if (!fromGroup || !toGroup) return;

    const fromIdx: number = fromGroup.packets.findIndex((p: any) => p.IdeTraffic === sourceId);
    const [movedPkt] = fromGroup.packets.splice(fromIdx, 1);

    if (targetType === 'packet') {
      // 插入到目标数据包的位置
      const toIdx: number = toGroup.packets.findIndex((p: any) => p.IdeTraffic === targetItem.IdeTraffic);
      toGroup.packets.splice(toIdx, 0, movedPkt);
    } else {
      // 移动到分组头部
      toGroup.packets.unshift(movedPkt);
      toGroup.expanded = true;
    }
  }

  saveAllToStorage();
  // 重置状态
  dragInfo.type = null;
}

/** 生成短随机 ID（用于内部 id 字段） */
function uid(): string { return Date.now().toString(36) + Math.random().toString(36).slice(2,6) }

/** 生成随机字符串（小写字母 + 数字，用于 UUID 构建） */
function randomStr(len: number): string {
  const chars: string = 'abcdefghijklmnopqrstuvwxyz0123456789'
  let result: string  = ''
  for (let i = 0; i < len; i++) result += chars.charAt(Math.floor(Math.random() * chars.length))
  return result
}

/** 生成格式为 rep-XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX 的唯一标识符 */
function UUID(): string {
  return `rep-${randomStr(8)}-${randomStr(4)}-${randomStr(4)}-${randomStr(4)}-${randomStr(12)}`
}

// ── 分组操作 ──

/** 添加新分组（可指定名称，默认自动编号） */
/**
 * 分组名显示归一化：分组名是**持久化数据**（`replay_groups.json`），中文界面下创建的「默认分组」
 * 或「分组 2」在切到英文后会原样显示中文。这里只对**默认名**做显示侧换算（不改数据、不需迁移）：
 * 命中「默认分组 / Default group」或「分组 N / Group N」时，按当前语言重新渲染。
 * 用户自定义的分组名一律原样显示（那是用户数据，不该被翻译）。
 */
function groupDisplayName(g: any): string {
  const raw = String(g?.name || '')
  const def = [t('Replay.DefaultGroup'), '默认分组', 'Default group']
  if (def.includes(raw)) return t('Replay.DefaultGroup')
  const m = raw.match(/^(?:分组|Group)\s*(\d+)$/)
  if (m) return t('Replay.DefaultGroupName', { n: m[1] })
  return raw
}

function addGroup(name: string = '') {
  const id: string = uid()
  const IdeTraffic: string = UUID()

  groups.value.push({
    id,
    IdeTraffic,
    name: name || t('Replay.DefaultGroupName', { n: groups.value.length + 1 }),
    expanded: true,
    editing: false,
    packets: []
  })

  activeGroupId.value = IdeTraffic
  saveAllToStorage()
}

/** 展开或收起分组 */
function toggleGroup(IdeTraffic: string) {
  const g: any = groups.value.find((g: any) => g.IdeTraffic === IdeTraffic)
  if (g) { g.expanded = !g.expanded; activeGroupId.value = IdeTraffic }
}

/** 进入分组重命名内联编辑状态 */
function renameGroup(group: any) {
  group.editing = true
  nextTick(() => {
    const el = groupInputRefs[group.IdeTraffic]
    if (el) { el.focus(); el.select() }
  })
}

/** 完成分组名称编辑 */
function finishGroupEdit(group: any) { group.editing = false; saveAllToStorage() }

/** 删除分组（含确认弹窗） */
async function deleteGroup(group: any) {
  // 调用美化的确认弹窗
  const confirmed: boolean = await $alert.confirm(
      t('common.confirmDelete'),
      t('Replay.Confirm.DeleteGroup', { name: group.name }),
      { type: 'error', confirmText: t('common.deleteNow') }
  )

  if (confirmed) {
    const idx: number = groups.value.findIndex((g: any) => g.IdeTraffic === group.IdeTraffic)
    if (idx !== -1) groups.value.splice(idx, 1)
    if (activeGroupId.value === group.IdeTraffic) { activeGroupId.value = null; activePacketId.value = null }
    pruneReuseOrder()
    pruneSelection()
    saveAllToStorage()
  }

}

/** 当前可见（搜索过滤后）的数据包 IdeTraffic 顺序表，供 Shift 区间选择用 */
const visiblePacketIds = computed<string[]>(() =>
  filteredGroups.value.flatMap((g: any) => (g.packets || []).map((p: any) => p.IdeTraffic))
)

function isPacketSelected(pkt: any): boolean {
  return !!pkt && selPackets.value.includes(pkt.IdeTraffic)
}
function isGroupSelected(group: any): boolean {
  return !!group && selGroups.value.includes(group.IdeTraffic)
}

/** 把多选收敛为「只选某一个数据包」 */
function selectOnlyPacket(IdeTraffic: string) {
  selGroups.value = []
  selPackets.value = [IdeTraffic]
  selAnchor.value = IdeTraffic
}

/** 普通点选：单选并切换激活包；Shift：锚点→当前的连续区间；Ctrl：加/减当前包 */
function onPacketClick(e: MouseEvent, pkt: any) {
  if (e.shiftKey && selAnchor.value) {
    const ids: string[] = visiblePacketIds.value
    const a: number = ids.indexOf(selAnchor.value)
    const b: number = ids.indexOf(pkt.IdeTraffic)
    if (a !== -1 && b !== -1) {
      selPackets.value = ids.slice(Math.min(a, b), Math.max(a, b) + 1)
      return
    }
  }
  if (e.shiftKey || e.ctrlKey || e.metaKey) {
    const cur: string[] = selPackets.value
    selPackets.value = cur.includes(pkt.IdeTraffic)
      ? cur.filter((id: string) => id !== pkt.IdeTraffic)
      : [...cur, pkt.IdeTraffic]
    selAnchor.value = pkt.IdeTraffic
    return
  }
  selectOnlyPacket(pkt.IdeTraffic)
  selectPacket(pkt.IdeTraffic)
}

/** 分组标题：普通点击 = 展开收起；Shift/Ctrl 点击 = 把整个分组加入/移出多选 */
function onGroupHeaderClick(e: MouseEvent, group: any) {
  if (e.shiftKey || e.ctrlKey || e.metaKey) {
    const cur: string[] = selGroups.value
    selGroups.value = cur.includes(group.IdeTraffic)
      ? cur.filter((id: string) => id !== group.IdeTraffic)
      : [...cur, group.IdeTraffic]
    return
  }
  selGroups.value = []
  selPackets.value = []
  toggleGroup(group.IdeTraffic)
}

/** 删除数据包/分组后剔除失效的多选项 */
function pruneSelection() {
  const aliveP = new Set<string>()
  const aliveG = new Set<string>()
  for (const g of groups.value) {
    aliveG.add(g.IdeTraffic)
    for (const p of (g.packets || [])) aliveP.add(p.IdeTraffic)
  }
  selPackets.value = selPackets.value.filter((id: string) => aliveP.has(id))
  selGroups.value = selGroups.value.filter((id: string) => aliveG.has(id))
  if (selAnchor.value && !aliveP.has(selAnchor.value)) selAnchor.value = null
}

/** 树形框空白处右键：导入 / 导出全部 / 新建分组 */
function showBlankCtxMenu(e: MouseEvent) {
  groupCtx.show = false
  packetCtx.show = false
  Object.assign(blankCtx, { show:true, x:e.clientX, y:e.clientY })
}

// ── 导入 / 导出（2026-12-26）──
// 导出文件格式：{ format, version, exportedAt, groups:[{ name, expanded, packets:[…] }] }
//   - 分组与数据包保持树里的原始顺序，空白处右键导出 = 整棵树全部（含结构）；
//   - 选中若干分组/数据包右键导出 = 只导出所选（选分组 = 该分组下全部包）。
// 导入：空白处 = 按原结构新建分组还原；右键分组 = 追加到该分组；右键数据包 = 插到该包之后。
const EXPORT_FORMAT = 'tss-replay-export'
const EXPORT_VERSION = 1
// 仅运行时使用的包字段，导出时剔除
const RUNTIME_PKT_KEYS = ['editing', 'sending', 'status', 'rawBytes']

function serializePacket(p: any): any {
  const o: any = JSON.parse(JSON.stringify(p))
  for (const k of RUNTIME_PKT_KEYS) delete o[k]
  return o
}

/** 解析导出对象 → 统一的 [{ name, expanded, packets }]；非法返回 null */
function parseExportDoc(doc: any): Array<{ name: string; expanded: boolean; packets: any[] }> | null {
  let rawGroups: any[] = []
  if (Array.isArray(doc)) {
    // 兼容直接拿 replay_groups.json（裸数组）当导出文件
    rawGroups = doc
  } else if (doc && typeof doc === 'object' && Array.isArray(doc.groups)) {
    rawGroups = doc.groups
  } else if (doc && typeof doc === 'object' && Array.isArray(doc.packets)) {
    rawGroups = [doc]
  }
  if (!rawGroups.length) return null
  const out: any[] = []
  for (const g of rawGroups) {
    if (!g || typeof g !== 'object') continue
    const packets: any[] = (Array.isArray(g.packets) ? g.packets : [])
      .filter((p: any) => p && typeof p === 'object' && (p.requestText || p.wsUrl || p.SSEUrl))
      .map((p: any) => {
        const c: any = { ...p }
        for (const k of RUNTIME_PKT_KEYS) delete c[k]
        return c
      })
    out.push({ name: String(g.name || ''), expanded: g.expanded !== false, packets })
  }
  return out.length ? out : null
}

/** 当前多选 → 待导出的分组列表；无选中 = 全部 */
function collectExportGroups(): Array<{ name: string; expanded: boolean; packets: any[] }> {
  const pick = (g: any, pkts: any[]) => ({ name: g.name, expanded: g.expanded !== false, packets: pkts.map(serializePacket) })
  if (selPackets.value.length === 0 && selGroups.value.length === 0) {
    return groups.value.map((g: any) => pick(g, g.packets))
  }
  const out: any[] = []
  for (const g of groups.value) {
    if (selGroups.value.includes(g.IdeTraffic)) { out.push(pick(g, g.packets)); continue }
    const pkts: any[] = (g.packets || []).filter((p: any) => selPackets.value.includes(p.IdeTraffic))
    if (pkts.length) out.push(pick(g, pkts))
  }
  return out
}

/** 右键「导出所选 / 导出全部」：弹出系统保存框，写出 JSON */
async function exportSelection() {
  if (activePacketId.value) httpRef.value?.syncEditorToPacket?.(activePacketId.value)
  const list = collectExportGroups()
  const total: number = list.reduce((n, g) => n + g.packets.length, 0)
  if (total === 0) { $alert.warning(t('Replay.Export.Title'), t('Replay.Export.None'), 3000); return }
  const doc = {
    format:     EXPORT_FORMAT,
    version:    EXPORT_VERSION,
    exportedAt: new Date().toISOString(),
    groups:     list,
  }
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  const stamp = `${d.getFullYear()}${pad(d.getMonth() + 1)}${pad(d.getDate())}-${pad(d.getHours())}${pad(d.getMinutes())}${pad(d.getSeconds())}`
  try {
    const res = await window.api?.selectSaveFile?.(`replay-export-${stamp}.json`)
    if (!res || res.canceled || !res.filePath) return
    await writeFileDirect(res.filePath, new TextEncoder().encode(JSON.stringify(doc, null, 2)))
    $alert.success(t('Replay.Export.Title'), t('Replay.Export.Done', { n: total }), 3000)
  } catch (err: any) {
    $alert.error(t('Replay.Export.Failed'), String(err?.message ?? err), 4)
  }
}

/**
 * 右键「导入」：选文件 → 解析 → 落到目标位置（全部重新生成 IdeTraffic，避免与现有包冲突）
 * @param target.group 导入到哪个分组（缺省 = 按原结构新建分组还原）
 * @param target.after 插到哪个数据包之后（缺省 = 追加到末尾）
 */
async function importFromFile(target: { group?: any; after?: any } = {}) {
  let path: string | null = null
  try {
    path = await window.api?.selectFile?.()
  } catch (err: any) {
    $alert.error(t('Replay.Import.Failed'), String(err?.message ?? err), 4)
    return
  }
  if (!path) return
  let imported: any[] = []
  try {
    const raw: any = await window.api?.readFile?.(path)
    const text: string = (typeof raw === 'string' ? raw : new TextDecoder('utf-8').decode(raw as Uint8Array)).replace(/^\uFEFF/, '')
    const list = parseExportDoc(JSON.parse(text))
    if (!list) throw new Error(t('Replay.Import.Invalid'))
    // makePacket 补齐缺省字段；id/IdeTraffic 置空强制重新生成
    const rebuild = (p: any) => makePacket({ ...p, id: undefined, IdeTraffic: undefined, recordings: Array.isArray(p.recordings) ? p.recordings : [] })
    let firstId: string | null = null
    if (target.group) {
      const g: any = groups.value.find((x: any) => x.IdeTraffic === target.group.IdeTraffic)
      if (!g) return
      for (const ig of list) for (const p of ig.packets) imported.push(rebuild(p))
      const idx: number = target.after
        ? g.packets.findIndex((p: any) => p.IdeTraffic === target.after.IdeTraffic)
        : g.packets.length - 1
      g.packets.splice(idx + 1, 0, ...imported)
      g.expanded = true
    } else {
      for (const ig of list) {
        // 按原结构还原：文件里每个分组 → 新建一个同名分组，顺序与包顺序原样保留
        addGroup(ig.name || t('Replay.DefaultGroupName', { n: groups.value.length + 1 }))
        const g: any = groups.value[groups.value.length - 1]
        g.expanded = ig.expanded
        g.packets = ig.packets.map(rebuild)
        imported.push(...g.packets)
      }
    }
    firstId = imported[0]?.IdeTraffic ?? null
    if (firstId) selectPacket(firstId)
    pruneSelection()
    saveAllToStorage()
    $alert.success(t('Replay.Import.Title'), t('Replay.Import.Done', { n: imported.length }), 3000)
  } catch (err: any) {
    $alert.error(t('Replay.Import.Failed'), String(err?.message ?? err), 4)
  }
}

/** 显示分组右键菜单（右键的分组不在多选里时，多选收敛为它） */
function showGroupCtxMenu(e: MouseEvent, group: any) {
  packetCtx.show = false
  blankCtx.show = false
  if (!isGroupSelected(group)) { selGroups.value = [group.IdeTraffic]; selPackets.value = [] }
  Object.assign(groupCtx, { show:true, x:e.clientX, y:e.clientY, group })
}

// ── 数据包操作 ──

/** 创建数据包对象模板（所有字段带默认值） */
function makePacket(o: any = {}) {
  return {
    id:              o.id ?? uid(),
    name:            o.name || t('Replay.New.Request'),
    IdeTraffic:      o.IdeTraffic ?? UUID(),
    packetType:      o.packetType ?? 'http',
    wsIgnoreCert:    o.wsIgnoreCert ?? false,
    requestText:     o.requestText ?? 'GET / HTTP/1.1\r\nHost: example.com\r\nUser-Agent: Mozilla/5.0\r\n\r\n',
    responseText:    o.responseText || '',
    targetHost:      o.targetHost || '',
    isHttps:         o.isHttps ?? false,
    wsHeartbeatMsg:  o.wsHeartbeatMsg ?? '{"type":"ping"}',
    requestType:     o.requestType ?? 'raw',
    rawBytes:        o.rawBytes ?? null, // 底层字节（内存态，不持久化）：请求的**唯一真实数据**（2026-12-27「字节为真」，发送直接用它）
    // 2026-12-27：派生标记随包复制（副本 / 导入的包切到编辑器前发送分支要用到）
    requestBinary:       !!o.requestBinary,
    requestCharsetUsed:  o.requestCharsetUsed || '',
    responseBinary:      !!o.responseBinary,
    responseCharsetUsed: o.responseCharsetUsed || '',
    rawResponseBytes:    o.rawResponseBytes ?? null, // 响应原始字节（内存态）：编码胶囊切换时按它重解码
    // 每侧显式编码（2026-11-25）：'Auto' = 走自动链（协议头/meta/域名表/探测）；
    // 其它值 = 用户在这一侧胶囊上手动选的编码（'二进制' = 按字节直显），优先级高于
    // 「设置>页面编码」。随包持久化，重放/发送都按它走，保证字节闭环。
    requestCharset:  o.requestCharset || 'Auto',
    responseCharset: o.responseCharset || 'Auto',
    // 录制快照数组（2026-10-26）：录制开关打开后，每次发送追加一条 {请求内容,响应内容}；
    // 随 replay_groups.json 持久化，左侧每个请求包各自一份历史。
    recordings:      Array.isArray(o.recordings) ? o.recordings : [],
    // 发送实例唯一标识（2026-10-28）：sendUid 每次点击「发送」重新生成（对比基线按它
    // 精确绑定实例）；sendNo 是发送次数（左侧列表徽章 #N），未发送过为 0。
    sendUid:         o.sendUid ?? '',
    sendNo:          Number(o.sendNo) || 0,
    wsHeartbeatInterval: o.wsHeartbeatInterval ?? 5,
    method:          o.method ?? 'GET',
    lastStatus:      o.lastStatus || null,
    lastElapsed:     o.lastElapsed || null,
    lastResponseSize:o.lastResponseSize || null,
    lastSentAt:      o.lastSentAt || null,
    wsUrl:           o.wsUrl || '',
    wsHandshakeHeader: o.wsHandshakeHeader || o.requestText || '',
    wsMessages:      o.wsMessages ?? _parseWsMessages(o),
    SSEUrl:          o.SSEUrl  || '',
    SSEHeader:       o.SSEHeader || '',
    SSESendText:     o.SSEEventData || '',
    sseEvents:       o.sseEvents ?? _parseSseEvents(o),
    sending:         false,
    editing:         false,
    status:          null,
  }
}

/** 向指定分组添加新请求包并自动选中 */
function addPacketToGroup(group: any) {
  if (!group) return
  const pkt = makePacket()
  group.packets.push(pkt); group.expanded = true
  selectPacket(pkt.IdeTraffic); saveAllToStorage()
}

/** 向当前活动分组添加请求包（若无分组则自动创建） */
function addPacketToCurrentGroup() {
  let g: any = groups.value.find((g: any) => g.IdeTraffic === activeGroupId.value)
  if (!g) { if (groups.value.length === 0) addGroup(); g = groups.value[0] }
  addPacketToGroup(g)
}

/**
 * 选中指定请求包（切换激活包）
 * 流程：先同步旧包数据 → 断开旧连接 → 切换ID → 等待DOM更新
 */
async function selectPacket(IdeTraffic: any) {
  // 1. 切换前，让当前的编辑器把内容同步回数据对象
  if (activePacketId.value) {
    httpRef.value?.syncEditorToPacket?.(activePacketId.value)
    // 如果你有保存位置的逻辑，在这里调用
  }

  // 2. 执行切换
  activePacketId.value = IdeTraffic
  // 3. 强制断开其他协议连接（保持原逻辑）

  // 4. 等待 DOM 更新后，通知子组件刷新编辑器
  await nextTick()
  // 5. 让选中的数据包在侧边栏可见（2026-10-31）：外部「发送到重放模块」后新包通常在列表末尾，
  //    不滚动的话切过来根本看不出选中了哪条。block:'nearest' → 本来就可见时不动，用户点击无副作用。
  rootRef.value?.querySelector('.packet-active')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  if (activePacket.value?.packetType === 'http') {
    // 确保 ReplayHTTP 内部执行了 refresh() 和恢复光标的操作
    await httpRef.value?.initEditorForPacket?.(IdeTraffic)
  }
}


/**
 * 复制（克隆）数据包
 * BUG-10 修复：传入 id:undefined 和 IdeTraffic:undefined 强制重新生成
 */
function duplicatePacket(pkt: any, group: any) {
  const newPkt = makePacket({
    ...pkt,
    // 字节数组必须各持一份：原包 Hex 单字节修改是原地写（onReqHexPatch），共享会连带改掉副本
    rawBytes:         pkt.rawBytes instanceof Uint8Array ? pkt.rawBytes.slice() : null,
    rawResponseBytes: pkt.rawResponseBytes instanceof Uint8Array ? pkt.rawResponseBytes.slice() : null,
    name:       pkt.name + t('Replay.Label.Copy'),
    id:         undefined,
    IdeTraffic: undefined,
    recordings: [],   // 副本是全新数据包，不继承原包的录制历史（2026-10-26）
    sendUid:    undefined,  // 副本未发送过：唯一标识与发送序号归零（2026-10-28）
    sendNo:     undefined,
  })
  const idx: number = group.packets.findIndex((p: any) => p.IdeTraffic === pkt.IdeTraffic)
  group.packets.splice(idx + 1, 0, newPkt)
  selectPacket(newPkt.IdeTraffic); saveAllToStorage()
}

/** 右键「发送到重放模块」：复制当前数据包并选中副本（2026-10-26）
 *  - 实时状态：payload 为空，复制当前活动包（走 duplicatePacket）；
 *  - 历史快照预览：子组件传快照内容，按快照新建一个数据包（副本不继承录制历史）。
 */
function duplicateActivePacket(snapshot?: any) {
  const group: any = activeGroup.value
  if (!group) return
  if (snapshot) {
    const pkt: any = makePacket({
      ...snapshot,
      id:         undefined,
      IdeTraffic: undefined,
      recordings: [],
      sendUid:    undefined,  // 快照副本是全新数据包：唯一标识与发送序号归零（2026-10-28）
      sendNo:     undefined,
    })
    const idx: number = activePacket.value
      ? group.packets.findIndex((p: any) => p.IdeTraffic === activePacket.value.IdeTraffic)
      : group.packets.length - 1
    group.packets.splice(idx + 1, 0, pkt)
    group.expanded = true
    selectPacket(pkt.IdeTraffic)
    saveAllToStorage()
    return
  }
  const pkt: any = activePacket.value
  if (!pkt) return
  duplicatePacket(pkt, group)
}

/** 进入数据包重命名内联编辑状态 */
function renamePacket(pkt: any) {
  pkt.editing = true
  nextTick(() => {
    const el = packetInputRefs[pkt.IdeTraffic]
    if (el) { el.focus(); el.select() }
  })
}

/** 完成数据包重命名 */
function finishPacketEdit(pkt: any) { pkt.editing = false; saveAllToStorage() }

/** 清空指定包的响应数据 */
function clearResponse(pkt: any) {
  pkt.responseText = ''; pkt.lastStatus = pkt.lastElapsed = pkt.lastResponseSize = null
  httpRef.value?._refreshResponseEditor?.(activePacketId.value,1)
}

/** 删除数据包（含确认弹窗，删后自动选相邻包） */
async function deletePacket(pkt: any, group: any) {
// 调用美化的确认弹窗
  const confirmed: boolean = await $alert.confirm(
      t('common.confirmDelete'),
      t('Replay.Confirm.DeletePacket', { name: pkt.name }),
      { type: 'error', confirmText: t('common.deleteNow') }
  )

  if (confirmed) {
    // 执行删除逻辑
    const idx: number = group.packets.findIndex((p: any) => p.IdeTraffic === pkt.IdeTraffic)
    if (idx !== -1) group.packets.splice(idx, 1)
    if (activePacketId.value === pkt.IdeTraffic) {
      activePacketId.value = null
      const next: any = group.packets[idx] || group.packets[idx - 1]
      if (next) selectPacket(next.IdeTraffic)
    }
    pruneReuseOrder()
    pruneSelection()
    saveAllToStorage()
  }

  //if (!confirm(`确认删除「${pkt.name}」？`)) return

}

/** 显示数据包右键菜单（右键的数据包不在多选里时，多选收敛为它） */
function showPacketCtxMenu(e: MouseEvent, pkt: any, group: any) {
  groupCtx.show = false
  blankCtx.show = false
  if (!isPacketSelected(pkt)) selectOnlyPacket(pkt.IdeTraffic)
  Object.assign(packetCtx, { show:true, x:e.clientX, y:e.clientY, packet:pkt, group })
}

// ── 复用连接标记（2026-12-22）──

/** 仅 HTTP 数据包支持复用连接标记（WebSocket / SSE 有自己的连接语义） */
function isHttpPacket(pkt: any): boolean {
  return !!pkt && (!pkt.packetType || pkt.packetType === 'http')
}

/** 取数据包的复用连接序号（1 起；0 = 未标记） */
function reuseNoOf(pkt: any): number {
  if (!pkt) return 0
  return reuseOrder.value.indexOf(pkt.IdeTraffic) + 1
}

/** 右键「标记为复用连接 / 取消复用连接标记」：按点击顺序追加，取消后其余序号自动前移 */
function toggleReuseMark(pkt: any): void {
  if (!pkt) return
  if (!isHttpPacket(pkt)) {
    packetCtx.show = false
    return
  }
  const idx: number = reuseOrder.value.indexOf(pkt.IdeTraffic)
  if (idx >= 0) {
    reuseOrder.value = reuseOrder.value.filter((id: string) => id !== pkt.IdeTraffic)
  } else {
    reuseOrder.value = [...reuseOrder.value, pkt.IdeTraffic]
  }
  packetCtx.show = false
}

/** 清除全部复用连接标记 */
function clearReuseMarks(): void {
  reuseOrder.value = []
}

/** 右键「发送复用连接序列」：交给 ReplayHTTP 统一发送（它持有各包报文与响应处理逻辑） */
function sendReuseFromCtx(): void {
  packetCtx.show = false
  httpRef.value?.sendReuseSequence?.()
}

/** 删除数据包/分组后剔除失效的复用连接标记（保持剩余序号连续） */
function pruneReuseOrder(): void {
  if (reuseOrder.value.length === 0) return
  const alive = new Set<string>()
  for (const g of groups.value) {
    for (const p of (g.packets || [])) {
      if (isHttpPacket(p)) alive.add(p.IdeTraffic)
    }
  }
  const next: string[] = reuseOrder.value.filter((id: string) => alive.has(id))
  if (next.length !== reuseOrder.value.length) reuseOrder.value = next
}

/** 按类型添加新数据包到当前分组 */
function addPacketToCurrentGroupTyped(type: string = 'http') {
  let g: any = groups.value.find((g: any) => g.IdeTraffic === activeGroupId.value)
  if (!g) { if (groups.value.length === 0) addGroup(); g = groups.value[0] }
  const templates: any = {
    http: { name: t('Replay.New.Http'), packetType: 'http',
      requestText: 'GET / HTTP/1.1\r\nHost: example.com\r\nUser-Agent: Mozilla/5.0\r\n\r\n' },
    websocket: { name: t('Replay.New.Ws'), packetType: 'websocket',
      wsUrl: 'wss://echo.websocket.org', wsMessages: [], wsHeartbeatMsg: '{"type":"ping"}'  },
    sse: { name: t('Replay.New.Sse'), packetType: 'sse',
      SSEUrl: 'https://sse.dev/test', sseEvents: [],sseMethod:'GET' },
  }
  const pkt = makePacket(templates[type] || templates.http)
  g.packets.push(pkt); g.expanded = true
  selectPacket(pkt.IdeTraffic); saveAllToStorage()
}

// ── 持久化存储 ──

/** 将所有数据序列化并保存到 localStorage */
/**
 * 将分组数据序列化并保存到磁盘。
 * 写入前会剔除仅运行时使用的字段（如 editing、sending、status 等），
 * 以确保保存的文件保持整洁且具有良好的可移植性。
 */
async function saveAllToStorage() {
  if (activePacketId.value) {
    httpRef.value?.syncEditorToPacket?.(activePacketId.value)
  }

  const payload: any = groups.value.map((g: any) => ({
    id:          g.id,
    IdeTraffic:  g.IdeTraffic,
    name:        g.name,
    expanded:    g.expanded,
    packets:     g.packets.map((p: any) => ({
      id:               p.id,
      IdeTraffic:       p.IdeTraffic,
      name:             p.name,
      packetType:       p.packetType,
      requestText:      p.requestText,
      responseText:     p.responseText,
      targetHost:       p.targetHost,
      isHttps:          p.isHttps,
      requestType:      p.requestType,
      method:           p.method,
      // 每侧显式编码（2026-11-25；2026-12-27 起随 replay_groups.json 落盘）：
      // 重放请求侧「字节为真」，编码决定这段字节怎么显示 / 怎么回写，丢了会把非 UTF-8 包按 UTF-8 处理
      requestCharset:   p.requestCharset || 'Auto',
      responseCharset:  p.responseCharset || 'Auto',
      requestBinary:    !!p.requestBinary,
      lastStatus:       p.lastStatus,
      lastElapsed:      p.lastElapsed,
      lastResponseSize: p.lastResponseSize,
      lastSentAt:       p.lastSentAt,
      // 发送实例快照（2026-10-28）：recorded !== false 的落盘（录制包）；
      // 仅用于对比实例的临时快照不写盘，避免每次发送都把响应内容写进 replay_groups.json。
      recordings:       (p.recordings || []).filter((r: any) => r && r.recorded !== false),
      wsUrl:            p.wsUrl,
      wsHandshakeHeader:p.wsHandshakeHeader,
      wsMessages:       p.wsMessages,
      wsIgnoreCert:     p.wsIgnoreCert,
      wsHeartbeatEnabled:  p.wsHeartbeatEnabled,
      wsHeartbeatInterval: p.wsHeartbeatInterval,
      wsHeartbeatMsg:      p.wsHeartbeatMsg,
      wsAutoSendEnabled:   p.wsAutoSendEnabled,
      wsAutoSendInterval:  p.wsAutoSendInterval,
      wsAutoSendMsg:       p.wsAutoSendMsg,
      SSEUrl:          p.SSEUrl,
      SSEHeader:       p.SSEHeader,
      SSESendText:     p.SSESendText,
      sseEvents:       p.sseEvents,
      sseHeaders:      p.sseHeaders,
      sseIgnoreCert:   p.sseIgnoreCert,
      sseMethod:       p.sseMethod,
      sseBodyFormat:   p.sseBodyFormat,
      sseAutoReconnect:p.sseAutoReconnect,
      sseJsonDecode:   p.sseJsonDecode,
      sseShowRaw:      p.sseShowRaw,
    }))
  }))

  try {
    // ✅ 关键修复：剥离 Vue 响应式 Proxy，转为纯对象再传给 IPC
    const plain: any = JSON.parse(JSON.stringify(payload))
    const result: any = await window.api?.replay.write(REPLAY_FILE, plain)
    if (!result.ok) console.warn('[ReplayModule] 保存失败:', result.error)
  } catch (e: any) {
    console.warn('[ReplayModule] 保存异常:', e)
  }
}

/** 从 localStorage 读取并恢复所有数据 */
async function loadFromStorage() {
  try {
    const result: any = await window.api?.replay.read(REPLAY_FILE)
    if (!result.ok) {
      // 首次运行文件尚不存在 — 这不是错误
      console.log('[ReplayModule] 首次启动，尚无保存数据')
      return
    }
    groups.value = result.data.map((g: any) => ({
      ...g,
      editing: false, // 恢复运行时默认状态
      packets: (g.packets || []).map((p: any) => makePacket(p)) // 使用工厂函数重建数据包对象
    }))
  } catch (e: any) {
    console.warn('[ReplayModule] 加载异常:', e)
  }
}
/** 保存当前活动数据包 */
function saveCurrentPacket() {
  if (activePacketId.value) {
    // 将编辑器中的最新改动同步回数据包对象
    httpRef.value?.syncEditorToPacket?.(activePacketId.value)
  }
  saveAllToStorage()
}

/** 处理来自后端的异步响应回调 */
function handleResponse(data: any) {
  httpRef.value?.handleResponse?.(data)
}

/**
 * 从 incoming 的旧字段解析 WS 消息列表
 */
function _parseWsMessages(o: any) {
  if (!o.WebSocketSendMessage && !o.WebSocketResponseMessage) return []
  try {
    if (o.WebSocketSendMessage && o.WebSocketSendMessage.startsWith('[')) {
      return JSON.parse(o.WebSocketSendMessage)
    }
  } catch {}

  const msgs: any[] = []
  let idx: number = 0
  if (o.WebSocketSendMessage) {
    o.WebSocketSendMessage.split('\n---\n').forEach((chunk: string) => {
      if (!chunk.trim()) return
      msgs.push({ id: idx++, dir: 'send', ts: '', dataType: 'text', data: chunk.trim() })
    })
  }
  if (o.WebSocketResponseMessage) {
    o.WebSocketResponseMessage.split('\n---\n').forEach((chunk: string) => {
      if (!chunk.trim()) return
      msgs.push({ id: idx++, dir: 'recv', ts: '', dataType: 'text', data: chunk.trim() })
    })
  }
  return msgs
}

/**
 * 从 incoming 的旧字段解析 SSE 事件列表
 */
function _parseSseEvents(o: any) {
  if (!o.SSEResponseMessage) return []
  const events: any[] = []
  let idx: number = 0
  const blocks: string[] = o.SSEResponseMessage.split(/\n\n+/)
  for (const block of blocks) {
    if (!block.trim()) continue
    const ev: any = { id: idx++, ts: '', event: 'message', data: '', rawBase64: '' }
    for (const line of block.split('\n')) {
      if (line.startsWith('event:')) ev.event = line.slice(6).trim()
      else if (line.startsWith('data:'))  ev.data  = (ev.data ? ev.data + '\n' : '') + line.slice(5).trim()
      else if (line.startsWith('id:'))    ev.id    = line.slice(3).trim()
    }
    if (ev.data) events.push(ev)
  }
  return events
}

// ── 工具函数 ──

/** 将字节数格式化为可读字符串 */
function formatSize(bytes: number) {
  if (!bytes) return '0 B'
  const k: number = 1024, sizes: string[] = ['B', 'KB', 'MB', 'GB']
  const i: number = Math.floor(Math.log(bytes) / Math.log(k))
  return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i]
}

/** 根据 HTTP 状态码数值返回对应 CSS 样式类名 */
function statusClass(s: any) {
  if (!s) return ''
  const code: number = parseInt(s)
  if (code >= 200 && code < 300) return 'status-success'
  if (code >= 400) return 'status-error'
  return 'status-warn'
}

/** 全局点击时关闭所有右键弹出菜单 */
function closeAllMenus() {
  groupCtx.show = false
  packetCtx.show = false
  blankCtx.show = false
  addMenuVisible.value = false // 确保新建按钮菜单关闭

  if (httpRef.value?.editorCtx) httpRef.value.editorCtx.show = false
}

/** Ctrl+F 搜索转发到 HTTP 子组件 */
function onCtrlF() {
  httpRef.value?.openSearch?.()
}

/** 显示新建请求包下拉菜单 */
function showAddMenu(e: any) {
  // 获取按钮位置，让菜单弹出在按钮下方
  const rect: DOMRect = e.currentTarget.getBoundingClientRect()
  addMenuPos.top = rect.bottom + 5
  addMenuPos.left = rect.left

  // 切换显示状态
  addMenuVisible.value = !addMenuVisible.value
}

/**
 * 侧边栏宽度拖拽【BUG-9修复】
 */
function startSidebarDrag(e: MouseEvent) {
  const root = rootRef.value; if (!root) return
  const rootLeft: number = root.getBoundingClientRect().left

  const onMove = (ev: MouseEvent) => {
    const relX: number = ev.clientX - rootLeft
    sidebarWidth.value = Math.max(120, Math.min(480, relX))
  }
  const onUp = () => {
    document.removeEventListener('mousemove', onMove); document.removeEventListener('mouseup', onUp)
    document.body.style.cursor = document.body.style.userSelect = ''
  }
  document.body.style.cursor = 'col-resize'; document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMove); document.addEventListener('mouseup', onUp)
}


// 订阅TCP连接状态改变
const unbind: any = tcpBus.onStatusChange((status: any) => {
  // 1. 检查 status 是否合法
  if (!status || typeof status !== 'object') {
    return;
  }

  // 2. 使用可选链(Optional Chaining) 或 默认值
  const isConnected: boolean = status.connected === true;
  if (isConnected) {
    console.log("[ReplayModule] TCP 已连接");
    // 2026-12-23：重连/连接成功后主动拉一次节点列表（与设置页同源），列表为空时启动轮询
    refreshReplayNodeList();
  } else {
    // 明确判断为 false 时才清空，或者只要不是 true 就清空
    console.error("[ReplayModule] TCP 已断开或连接失败，原因:", status.reason || '未知');
    GConfig.ScanNodeArr = []; // 清空扫描节点
    httpRef.value?.onNodeOffline("");
  }

});

// ── 扫描节点列表：与「设置 > 基础设置 > 引擎节点管理」同源同步（2026-12-23）──
// 控制器只在 GUI 注册握手时推一次 GetSetConfig；扫描节点**后上线**不会推送 ——
// 先开 GUI、后启动节点时，设置页（打开时主动拉）能看到节点，而重放模块的下拉一直是空。
// 这里与 BruteForceModule（3.524）/ ScanSetting 同一套自愈：挂载、TCP 重连、页面可见切换时
// 发 GetGuiConfig 主动拉；列表为空时每 5s 轮询，拿到节点即停。
// 复用连接（2026-12-23 用户要求）**必须走节点发送**，所以下拉列表必须与设置页一致且能自愈。
function requestReplayNodeList(): void {
  try {
    const req = { CommandA: 'GetGuiConfig', Data: {} }
    void window.api?.TcpSend('MainGui', 'GetGuiConfig', '', '', JSON.stringify(req))
  } catch (err) {
    console.warn('[ReplayModule] 请求节点列表失败:', err)
  }
}

let replayNodePollTimer: any = 0
function stopReplayNodePoll(): void {
  if (replayNodePollTimer) { clearInterval(replayNodePollTimer); replayNodePollTimer = 0 }
}
function startReplayNodePoll(): void {
  if (replayNodePollTimer) return
  replayNodePollTimer = window.setInterval(() => {
    if ((GConfig.ScanNodeArr || []).length > 0) { stopReplayNodePoll(); return }
    requestReplayNodeList()
  }, 5000)
}

/** 主动拉一次节点列表（顺带刷新在线状态），列表为空则启动轮询 */
function refreshReplayNodeList(): void {
  requestReplayNodeList()
  const list: any[] = Array.isArray(GConfig.ScanNodeArr) ? GConfig.ScanNodeArr : []
  if (list.length === 0) startReplayNodePoll()
  else ensureReplayNodeSelection(list)
}

// 保留已选节点（已选节点暂时掉线时不悄悄替换）；未选时默认第一个
function ensureReplayNodeSelection(list: any[]): void {
  if (!GConfig.selectedNode && list.length > 0 && list[0]?.NodeUUID) {
    GConfig.selectedNode = list[0].NodeUUID
  }
}

// 拿到节点列表即停轮询 + 未选时默认第一个
watch(() => GConfig.ScanNodeArr, (arr: any) => {
  const list: any[] = Array.isArray(arr) ? arr : []
  if (list.length > 0) stopReplayNodePoll()
  ensureReplayNodeSelection(list)
})

// 模块页签变为可见 / 用户切回重放页签时刷新节点列表（与设置页同源，节点后上线也能看到）
watch(() => props.active, (on: boolean, prev: boolean) => {
  if (on && !prev) refreshReplayNodeList()
})


//重放模块HTTP收到Go语言TCP数据
function ReplayHttpTcpOnReceiveGoData() {
  console.log('[ReplayHttp] 监听TCP任务数据初始化');
  unsubscribeTcp = tcpBus.on('ReplayHttp', (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
    try {
      // 本频道同样是 tcpBus **扇出**广播：全系统每一帧都会到达这里（不只是重放模块的回包）。
      // 统一走 tcpBus.parseData（解码 + JSON.parse，失败返回 null），失败时**静默跳过**——
      // 非本模块的数据是常态，不是异常，打 warn 只会在控制台刷无关噪声（2026-09-23 实测）。
      const msg: any = tcpBus.parseData(data);
      if (!msg || typeof msg !== 'object') return;
      // 快速豁免：只看本模块关心的命令，避免为无关帧做无用分发
      if (!msg.CommandA) return;

      // 3. 根据命令类型分发逻辑
      if (msg.CommandA === "GetSetConfig") {
        // 1. 使用可选链安全提取
        const nodes: any = msg.Data?.UUIDConf?.GuiConfig?.ScanNodeArr;

        // 2. 赋值逻辑 (假设 GConf 是 reactive)
        // 注意：不打印原始数据（2026-09-23 用户明确：GUI 日志只捕获错误与警告，
        // 控制器 TCP 过来的原始数据不得打进日志/控制台——曾把当天日志刷到 24.8MB）
        if (Array.isArray(nodes)) {
          GConfig.ScanNodeArr = nodes;
          // 节点全部掉线后列表被清空：重新进入轮询，节点回来自动恢复
          if (nodes.length === 0) startReplayNodePoll();
        } else {
          console.warn("[ReplayHttp] ScanNodeArr 路径正确但数据不是数组或为空");
          GConfig.ScanNodeArr = [];
        }

        GConfig.PageEncoding = msg.Data?.UUIDConf?.PageEncoding ?? 'Auto';//页面编码设置
        // 2026-10-20：重放请求统一走「设置 > 基础设置 > 安全测试代理地址」（2026-11-01 起更名
        // 「全局出口代理」，且控制器转发时会以保存值为权威覆写载荷 ProxyUrl——本快照只作展示/本机直发用）。
        // 原先是 CaptureDownProxyAddress（被动流量下行代理），用户设置安全测试代理后重放不生效。
        GConfig.proxyUrl = msg.Data?.UUIDConf?.SecTestProxyAddress ?? '';
      }else{
        httpRef.value?.ReplayTcpOnReceive(commStr1, commStr2, commStr3, commStr4, source, msg)
      }

    } catch (err: any) {
      // 打印完整的错误堆栈，方便定位
      console.error('❌ [ReplayHttp] handleReceivedData 运行时崩溃:', err);
    }
  });
}



/**
 * 接收从流量表格「发送到重放模块」发来的数据包
 * 自动解析 Host、Path、Method 和协议类型，创建新数据包并选中
 * 事件来源（2026-09-29）：props.incomingPacket watch + eventBus『newTask:sendToReplayRaw』
 * （拦截数据包编辑器右键菜单，载荷带 rawBase64 原始字节——base64 → Uint8Array 逐字节还原，
 * 二进制包跨组件传递不损坏；requestText 字段仅用于非空校验与兜底）
 */
function receivePacket(incoming: any) {
  // 不打印原始数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
  if (!incoming || typeof incoming !== 'object') return
  if (!incoming.requestText) { console.warn('非法数据，已忽略'); return }

  // 归一化会 base64 → 文本（UTF-8）；但响应字段交给 ReplayHTTP 时必须是**原始口径**：
  // 控制器来的 base64 由显示链路按页面编码解码，面板来的纯文本直接显示。
  // 所以先留一份原始对象。见 HttpReceivePacket 同款说明。
  const rawIncoming: any = incoming

  // 控制器流量行里 RawRequestOriginal/RawResponseOriginal 是 **base64**（Go 侧是 []byte），
  // 而面板（审计/AI）构造的载荷是**纯文本** —— 统一还原后再用（见 decodeMaybeBase64Text）。
  incoming = normalizeReplayPacket(incoming)

  if (groups.value.length === 0) addGroup(t('Replay.DefaultGroup'))
  const group: any = groups.value.find(g => g.IdeTraffic === activeGroupId.value) || groups.value[0]

  // 解析目标 Host（2026-12-03：统一归一成 host[:port] —— Domain 可能带 scheme/路径，
  // 它是「真实连接地址」，重放页标签/发送都按它初始化）
  let host: string = normalizeConnectHost(incoming.Domain || incoming.targetHost || '')
  if (!host && incoming.RawRequestOriginal) {
    const m = incoming.RawRequestOriginal.match(/^Host:\s*(.+)$/im); if (m) host = m[1].trim()
  }

  // trafficData.rawBytes 是后端传来的 Uint8Array 或 Base64 字符串
  let rawBytes: any
  if (incoming.rawBytes instanceof Uint8Array) {
    rawBytes = incoming.rawBytes
  } else if (typeof incoming.rawBase64 === 'string') {
    // Base64 → Uint8Array
    const bin: string = atob(incoming.rawBase64)
    rawBytes = new Uint8Array(bin.length)
    for (let i: number = 0; i < bin.length; i++) rawBytes[i] = bin.charCodeAt(i)
  } else {
    // 兜底：纯文本转字节
    rawBytes = latin1ToBytes(incoming.requestText || '')
  }

  // 解析请求路径
  let cleanPath: string = '/'
  try {
    const raw: string = incoming.Url || incoming.URL || '/'
    cleanPath  = raw.startsWith('http') ? new URL(raw).pathname : raw.split('?')[0] || '/'
  } catch {}

  const method: string  = incoming.Method || 'GET'
  const wsFlag: number  = parseInt(incoming.wsFlag) || 0
  const isHttps: boolean = (incoming.Proto || incoming.isHttps || '').toString().toLowerCase().includes('https')

  let packetType: string = 'http'
  if (wsFlag === 1) packetType = 'websocket'
  if (wsFlag === 2) packetType = 'sse'

  const pkt: any = makePacket({
    name:         `[${packetType.toUpperCase()}] ${method} ${cleanPath}`,
    IdeTraffic:   incoming.IdeTraffic || UUID(),
    packetType,
    requestType: 'raw',
    rawBytes,                          // ← 底层字节，唯一真实数据
    requestText: uint8ArrayToBase64(rawBytes), // base64 口径：装载走 b64ToEditorText 智能解码显示（latin1 明文口径对非 ASCII 会乱码）
    // 用**归一化前**的原始值：base64 → ReplayHTTP 按页面编码解码；纯文本 → 原样显示。
    responseText: rawIncoming.RawResponseOriginal || rawIncoming.responseText || '',
    targetHost: host, isHttps, method,
    wsUrl:               incoming.wsUrl || '',
    wsHandshakeHeader:  incoming.RawRequestOriginal || '',
    WebSocketSendMessage:     incoming.WebSocketSendMessage || '',
    WebSocketResponseMessage: incoming.WebSocketResponseMessage || '',
    wsIgnoreCert:       incoming.wsIgnoreCert ?? false,
    wsHeartbeatEnabled: incoming.wsHeartbeatEnabled ?? false,
    wsHeartbeatInterval: incoming.wsHeartbeatInterval ?? 30,
    wsHeartbeatMsg:     incoming.wsHeartbeatMsg ?? '{"type":"ping"}',
    wsAutoSendEnabled:  incoming.wsAutoSendEnabled ?? false,
    wsAutoSendInterval: incoming.wsAutoSendInterval ?? 5,
    wsAutoSendMsg:      incoming.wsAutoSendMsg || '',
    sseHeaders:         incoming.sseHeaders ?? [],
    sseIgnoreCert:     incoming.sseIgnoreCert ?? false,
    sseMethod:          incoming.sseMethod ?? 'GET',
    sseBodyFormat:      incoming.sseBodyFormat ?? 'none',
    sseAutoReconnect:   incoming.sseAutoReconnect ?? false,
    sseJsonDecode:      incoming.sseJsonDecode ?? true,
    sseShowRaw:         incoming.sseShowRaw ?? false,
    SSEUrl:         incoming.SSEUrl    || '',
    SSESendText:    incoming.SSEEventData || '',
    SSEResponseMessage: incoming.SSEResponseMessage || '',
    SSEEventType:   incoming.SSEEventType      || '',
  })

  group.packets.push(pkt)
  group.expanded = true
  sidebarCollapsed.value = false
  selectPacket(pkt.IdeTraffic)
  saveAllToStorage()
}


/**
 * HttpReceivePacket 接收从流量表格HTTP「发送到重放模块」发来的数据包
 * 自动解析 Host、Path、Method 和协议类型，创建新数据包并选中
 */
function HttpReceivePacket(incoming: any) {
  // 不打印原始数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
  if (!incoming || typeof incoming !== 'object') return
  if (!incoming.RequestHeadersRaw) { console.warn('非法数据，已忽略'); return }

  // 原始载荷口径（归一化前）：用于判断"字节口径"还是"文本口径"，以及响应字段的原始值。
  const rawIncoming: any = incoming
  // 控制器流量行：RequestHeadersRaw/RawRequestOriginal 是 base64；审计/AI 面板：纯文本。
  const hadBase64Fields = [rawIncoming.RequestHeadersRaw, rawIncoming.RawRequestOriginal]
      .some((v: unknown) => typeof v === 'string' && v && decodeMaybeBase64Text(v) !== v)

  // 同 receivePacket：控制器流量行带的是 base64，先统一还原（头部字段由
  // buildRawHttpRequest 内部再兜一次，见 decodeMaybeBase64Text 的说明）。
  incoming = normalizeReplayPacket(incoming)

  if (groups.value.length === 0) addGroup(t('Replay.DefaultGroup'))
  const group: any = groups.value.find(g => g.IdeTraffic === activeGroupId.value) || groups.value[0]

  // 解析目标 Host（2026-12-03：统一归一成 host[:port]，见 receivePacket 同款说明）
  let host: string = normalizeConnectHost(incoming.Domain  || '')
  if (!host && incoming.RawRequestOriginal) {
    const m = incoming.RawRequestOriginal.match(/^Host:\s*(.+)$/im); if (m) host = m[1].trim()
  }

  // trafficData.rawBytes 是后端传来的 Uint8Array 或 Base64 字符串
  let rawBytes: any =  buildRawHttpRequest(incoming)

  // 解析请求路径
  let cleanPath: string = '/'
  try {
    const raw: string = incoming.URL ?? '/'
    cleanPath  = raw.startsWith('http') ? new URL(raw).pathname : raw.split('?')[0] || '/'
  } catch {}

  const Method: string  = incoming.Method || 'GET'
  const isHttps: boolean = (incoming.TLS || '').toString().toLowerCase().includes('https')

  const pkt: any = makePacket({
    name:         `[http] ${Method} ${incoming.Title} ${cleanPath}`,
    IdeTraffic:   UUID(),//使用新的UUID，否则一个数据包发送两次到重放模块会导致重复的问题
    packetType: 'http',
    requestType: 'raw',
    rawBytes,                          // ← 底层字节，唯一真实数据
    // ★ 2026-11-11 修复（用户报障：扫描URL 中文正常，发送到重放后乱码）：
    //   旧实现把原始字节逐字节摊成 latin1 明文（bytesToLatin1），
    //   既不是 base64 也不是解码后的文本，ReplayHTTP 的明文分支会原样显示 ⇒ 必乱码，
    //   且页面编码设置（UTF-8/GBK）对它完全无效。
    //   现在：字节口径（控制器流量行）→ 传 base64，显示链路按页面编码解码；
    //         文本口径（审计/AI 面板）→ 传 UTF-8 还原的文本（本身就是解码后内容，不再二次转码）。
    requestText: hadBase64Fields
        ? uint8ArrayToBase64(rawBytes)
        : new TextDecoder('utf-8', { fatal: false }).decode(rawBytes),
    // 响应同理：base64（控制器）交给显示链路按页面编码解；纯文本（面板）原样显示。
    responseText: rawIncoming.RawResponseOriginal || rawIncoming.responseText || '',
    targetHost: host,
    isHttps: isHttps,
    Method: Method,
    // 每侧显式编码（2026-11-25）：扫描URL 的编码胶囊选过的值随载荷带过来，
    // 重放侧直接沿用，不再重新自动判定 —— 否则"扫描URL 里正常、发到重放又乱码"。
    requestCharset: String(rawIncoming.RequestCharset || 'Auto') || 'Auto',
    responseCharset: String(rawIncoming.ResponseCharset || 'Auto') || 'Auto',
  })

  group.packets.push(pkt)
  group.expanded = true
  sidebarCollapsed.value = false
  selectPacket(pkt.IdeTraffic)
  saveAllToStorage()
}

/**
 * 握手包重放拿到 101（ReplayHTTP 的 open-ws-session，2026-12-27）：
 * 用节点回传的 ws(s):// 地址 + 原握手里除握手专用头以外的头（Cookie / Origin / User-Agent…）
 * 建一个 WebSocket 数据包并立即连接；同一个 HTTP 包再次点击回到同一个会话。
 */
function openWsSessionFromHttp(httpPkt: any) {
  const wsUrl: string = String(httpPkt?.wsUpgradedUrl || '')
  if (!wsUrl) return

  let group: any = null
  for (const g of groups.value) {
    if ((g.packets || []).some((p: any) => p.IdeTraffic === httpPkt.IdeTraffic)) { group = g; break }
  }
  if (!group) group = groups.value.find(g => g.IdeTraffic === activeGroupId.value) || groups.value[0]
  if (!group) return

  const headersText: string = wsHandshakeHeadersFromHttpPacket(httpPkt)
  let wsPkt: any = null
  if (httpPkt.wsSessionId) wsPkt = group.packets.find((p: any) => p.IdeTraffic === httpPkt.wsSessionId)
  if (!wsPkt) {
    wsPkt = makePacket({
      IdeTraffic:   UUID(),
      packetType:   'websocket',
      name:         `[WEBSOCKET] ${wsUrl}`,
      targetHost:   normalizeConnectHost(wsUrl),
      wsUrl,
      wsHandshakeHeader: headersText,
    })
    group.packets.push(wsPkt)
    httpPkt.wsSessionId = wsPkt.IdeTraffic
  }
  group.expanded = true
  selectPacket(wsPkt.IdeTraffic)
  void nextTick(() => {
    wsRef.value?.applyConfig?.({ wsUrl, headers: headersText }, wsPkt)
    void wsRef.value?.wsConnect?.()
  })
  saveAllToStorage()
}

/** 从 HTTP 握手包里提取建会话要带的头：去掉 Host 与 WebSocket 握手专用头（连接库会自己生成）。 */
function wsHandshakeHeadersFromHttpPacket(httpPkt: any): string {
  let text: string = ''
  try {
    if (httpPkt?.rawBytes instanceof Uint8Array) text = new TextDecoder('utf-8', { fatal: false }).decode(httpPkt.rawBytes)
    else if (typeof httpPkt?.requestText === 'string' && httpPkt.requestText) text = base64ToUtf8(httpPkt.requestText)
  } catch { text = '' }
  const skip = new Set(['host', 'connection', 'upgrade', 'sec-websocket-key', 'sec-websocket-version',
                        'sec-websocket-protocol', 'sec-websocket-extensions'])
  const lines: string[] = text.split(/\r?\n/).slice(1) // 第一行是请求行
  const out: string[] = []
  for (const line of lines) {
    if (!line.trim()) break // 空行之后是请求体
    const i: number = line.indexOf(':')
    if (i <= 0) continue
    if (skip.has(line.slice(0, i).trim().toLowerCase())) continue
    out.push(line)
  }
  return out.join('\n')
}

/**
 * WebsocketReceivePacket 接收从流量表格Websocket「发送到重放模块」发来的数据包
 * 自动解析 Host、Path、Method 和协议类型，创建新数据包并选中
 */
function WebsocketReceivePacket(incoming: any) {
  // 不打印原始数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
  if (!incoming || typeof incoming !== 'object') return
  if (!incoming.wsUrl) {
    $alert.warning(t('Replay.Alert.ReceivedData'),t('Replay.Alert.MissingWsUrl'),3)
    return
  }

  if (groups.value.length === 0) addGroup(t('Replay.DefaultGroup'))
  const group: any = groups.value.find(g => g.IdeTraffic === activeGroupId.value) || groups.value[0]

  // 解析目标 Host（2026-12-03：统一归一成 host[:port]，见 receivePacket 同款说明）
  let host: string = normalizeConnectHost(incoming.wsUrl || '');
  if (!host && incoming.wsHandshakeHeader) {
    const m = incoming.wsHandshakeHeader.match(/^Host:\s*(.+)$/im); if (m) host = m[1].trim()
  }

  // trafficData.rawBytes 是后端传来的 Uint8Array 或 Base64 字符串
  const packetType: string = 'websocket'
  const pkt: any = makePacket({
    name:         `[${packetType.toUpperCase()}] ${incoming.wsUrl}`,
    IdeTraffic:   UUID(),
    packetType: packetType,
    requestType: 'raw',
    StatusType:     incoming.StatusType,//状态类型 0 = 建立连接（握手，有完整请求/响应协议头）     1 = 发送数据（客户端 → 服务器，只显示消息体）    2 = 接收数据（服务器 → 客户端，只显示消息体）     3 = 关闭连接
    responseText: incoming.RawResponseOriginal || incoming.responseText || '',
    targetHost: host,
    wsUrl:               incoming.wsUrl || '',
    wsHandshakeHeader:  incoming.wsHandshakeHeader || '',
    WebSocketSendMessage:     base64ToUtf8(incoming.WebSocketSendMessage) || '',
    WebSocketResponseMessage: base64ToUtf8(incoming.WebSocketResponseMessage) || '',
    wsIgnoreCert:       incoming.wsIgnoreCert ?? false,
    wsHeartbeatEnabled: incoming.wsHeartbeatEnabled ?? false,
    wsHeartbeatInterval: incoming.wsHeartbeatInterval ?? 30,
    wsHeartbeatMsg:     incoming.wsHeartbeatMsg ?? '{"type":"ping"}',//心跳包默认消息
    wsAutoSendEnabled:  incoming.wsAutoSendEnabled ?? false,
    wsAutoSendInterval: incoming.wsAutoSendInterval ?? 5,
    wsAutoSendMsg:      incoming.wsAutoSendMsg || '',
  })

  group.packets.push(pkt)
  group.expanded = true
  sidebarCollapsed.value = false
  selectPacket(pkt.IdeTraffic)


//设置当前页面地址输入框、发送消息等默认内容
//  直接把刚创建的 pkt 传进去，不依赖 props.activePacket 的更新时机
  wsRef.value?.applyConfig?.({
    wsUrl: incoming.wsUrl,
    ignoreCert: incoming.wsIgnoreCert,
    headers: incoming.wsHandshakeHeader,
    heartbeatMsg: incoming.wsHeartbeatMsg ?? '{"type":"ping"}',
    heartbeatInterval: incoming.wsHeartbeatInterval ?? 30,
    heartbeatEnabled: incoming.wsHeartbeatEnabled ?? false,
    sendInput: base64ToUtf8(incoming.WebSocketSendMessage) || base64ToUtf8(incoming.WebSocketResponseMessage) || '',
  }, pkt)

  saveAllToStorage()
}

/**
 * SSEReceivePacket 接收从流量表格Websocket「发送到重放模块」发来的数据包
 * 自动解析 Host、Path、Method 和协议类型，创建新数据包并选中
 */
function SSEReceivePacket(incoming: any) {
  // 不打印原始数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
  if (!incoming || typeof incoming !== 'object') return
  if (!incoming.SSEUrl) {
    $alert.warning(t('Replay.Alert.ReceivedData'),t('Replay.Alert.MissingSseUrl'),3)
    return
  }

  if (groups.value.length === 0) addGroup(t('Replay.DefaultGroup'))
  const group: any = groups.value.find(g => g.IdeTraffic === activeGroupId.value) || groups.value[0]

  // 解析目标 Host
  let host: string = incoming.SSEUrl || '';
  if (!host && incoming.wsHandshakeHeader) {
    const m = incoming.wsHandshakeHeader.match(/^Host:\s*(.+)$/im); if (m) host = m[1].trim()
  }

  // trafficData.rawBytes 是后端传来的 Uint8Array 或 Base64 字符串
  const packetType: string = 'sse'
  const msg: string ='event:'+ incoming.SSEEventType +"\r\n"+"data: "+incoming.SSEEventData

  const pkt: any = makePacket({
    name:         incoming.name,
    IdeTraffic:   UUID(),
    packetType:   packetType,
    requestType: 'raw',
    StatusType:     incoming.StatusType,//0=建立连接 1=SSE事件 3=关闭连接（无发送）
    sseHeaders:         [],              // 先给空数组，applyConfig 会用 splice 填入
    sseIgnoreCert:      true,
    sseMethod:          'GET',
    sseBodyFormat:   'none',
    SSEEventType:   incoming.SSEEventType      || '',
    sseAutoReconnect:  false,
    sseJsonDecode:      true,
    sseShowRaw:         incoming.sseShowRaw ?? false,
    SSEUrl:         incoming.SSEUrl    || '',
    sseSendText:    incoming.SSEEventData || '',
    SSEResponseMessage: incoming.SSEResponseMessage || '',
  })

  group.packets.push(pkt)
  selectPacket(pkt.IdeTraffic)
  group.expanded = true
  sidebarCollapsed.value = false
  // 直接把刚创建的 pkt 传进去，不依赖 props.activePacket 的更新时机
  //设置当前页面地址输入框、发送消息等默认内容
  sseRef.value?.applyConfig?.({
    SSEUrl:          incoming.SSEUrl,
    sseMethod:       'GET',
    sseIgnoreCert:   true,
    headers:         incoming.SSEHeader ?? '',
    sseSendText:     incoming.SSEEventData || '',   // ← 改：Body 输入框填事件数据
    sseBodyFormat:   'none',
    sendInput:       incoming.SSEEventData || '',   // ← 改：发送调试框填事件数据
    sseAutoReconnect: false,
    sseJsonDecode:   true,
    sseShowRaw:      incoming.sseShowRaw ?? false,
  }, pkt)

  selectPacket(pkt.IdeTraffic)

  saveAllToStorage()
}


onMounted(async () => {
  // 订阅 Electron 数据
  ReplayHttpTcpOnReceiveGoData();
  await loadFromStorage()
  // 2026-12-23：挂载后主动拉一次节点列表（与设置页同源），列表为空时启动每 5s 轮询自愈。
  // 不能只靠 onStatusChange(isConnected)：组件往往在 TCP 已连接之后才挂载，
  // 那条 connected=true 回调不会再触发，列表会一直空。
  refreshReplayNodeList()
  eventBus.on('newTask:sendToReplayHTTP', HttpReceivePacket);
  eventBus.on('newTask:sendToReplayWebsocket', WebsocketReceivePacket);
  eventBus.on('newTask:sendToReplaySSE', SSEReceivePacket);
  // 拦截数据包编辑器右键「发送到重放模块」（2026-09-29）：rawBase64 原始字节直达，二进制不损坏
  eventBus.on('newTask:sendToReplayRaw', receivePacket);

  eventBus.on('update:encoding-changed', (newEncoding: any) => {
    GConfig.PageEncoding = newEncoding;
    console.log('[重放模块]收到编码切换通知:', newEncoding);
    // 在这里执行你的逻辑，比如刷新列表或重新解码字符串
  });
})

onBeforeUnmount(() => {
  saveAllToStorage()
  wsRef.value?.disconnectAll?.()
  sseRef.value?.disconnectAll?.()
  eventBus.off('newTask:sendToReplayHTTP', HttpReceivePacket)
  eventBus.off('newTask:sendToReplayWebsocket', WebsocketReceivePacket)
  eventBus.off('newTask:sendToReplaySSE', SSEReceivePacket)
  eventBus.off('newTask:sendToReplayRaw', receivePacket)
})

onUnmounted(() => {
  unbind(); // 必须TCP连接状态取消订阅，防止内存泄漏
  if (unsubscribeTcp) {
    unsubscribeTcp();
    unsubscribeTcp = null;
  }
});

// 监听外部传入的数据包 prop
watch(
    () => props.incomingPacket,
    (v: any) => {
      if (v) receivePacket(v)
    },
    { immediate: true }
)

// 暴露给父组件调用的方法
defineExpose({ receivePacket, handleResponse, addGroup, addPacketToCurrentGroup })
</script>

<style src="@/components/css/ReplayModule.css" scoped></style>
