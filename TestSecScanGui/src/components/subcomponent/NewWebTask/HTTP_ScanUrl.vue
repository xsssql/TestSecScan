<template>
  <div class="http-tab-panel">

    <!-- 搜索触发按钮 + 添加URL -->
    <div class="form-row">
      <div class="form-group-horizontal" style="flex:1;">
        <label class="form-label-port">{{ cn.NewWebTask_AddUrl }}:</label>
        <input
            v-model="urlInput"
            type="text"
            class="form-input-search"
            :placeholder="$t('common.urlSearchPlaceholder')"
            @keyup.enter="handleEnterSearch"
        />
        <button class="btn btn-primary" @click="addUrlSubmit">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M22 2L11 13"/><path d="M22 2L15 22 11 13 2 9l20-7z"/>
          </svg>
          {{ cn.NewWebTask_AddUrl }}
        </button>
        <!-- 批量导入文件（2026-12-14）：与右键「批量导入URL」同一实现，支持
             txt（纯 URL）/ csv / json / xlsx，自动识别格式并规范化为抓包口径 -->
        <button class="btn btn-secondary" :title="$t('common.importFileTip')" @click="pickImportFile">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>
            <polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/>
          </svg>
          {{ $t('common.importFile') }}
        </button>
      </div>
      <div class="form-group-horizontal" style="flex:0 0 auto;">
        <button class="search-trigger" @click="emit('openFilter')" @contextmenu.stop>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
          </svg>
          {{ cn.NewWebTask_filter }} 
          <!-- 过滤器 -->
        </button>
      </div>
    </div>

    <!-- 进度条 -->
    <div class="progress-container">
      <div class="progress-bar" :class="progressColorClass" :style="{ width: progressValue + '%' }"></div>
    </div>

    <!-- 数据表格区域（2026-12-14：整个区域支持拖入文件导入，等价右键「批量导入URL」） -->
    <div
        class="table-section"
        :class="{ 'drop-active': dropActive }"
        @dragenter.prevent.stop="onDragEnter"
        @dragover.prevent.stop="onDragOver"
        @dragleave.prevent.stop="onDragLeave"
        @drop.prevent.stop="onDrop"
    >
      <div v-if="dropActive" class="drop-hint">{{ $t('common.dropFileHint') }}</div>
      <div
          ref="tableContainerRef"
          class="table-container"
          tabindex="0"
          :style="{ height: tableHeight + 'px', overflow: 'auto' }"
          @scroll="onTableScroll"
          @contextmenu.prevent="showContextMenu($event)"
      >
        <table class="data-table" style="table-layout:fixed;">
          <thead class="table-header">
          <tr>
            <!-- checkbox 列 -->
            <th class="checkbox-column" :style="{ width: checkboxColWidth + 'px' }">
              <div class="checkbox-wrapper">
                <!-- 受控全选框（2026-11-07）：视觉状态由数据驱动（:checked/:indeterminate），
                     修复"列表全选时表头显示未选、列表全空时表头显示已选"的反向不一致 ——
                     根因：裸 checkbox 的视觉状态由浏览器自行翻转，叠加 toggle 语义的 change
                     处理（视觉翻一次+数据翻一次）后两者经常相反。WS/SSE 两个同源表格同修。 -->
                <input type="checkbox" :checked="isAllSelected" :indeterminate="isIndeterminate" @change="TaskListTabSelectAll" />
                <span class="column-title">ID</span>
              </div>
              <div class="resize-handle" @mousedown.stop="onResizeCheckboxCol" :title="$t('common.dragColumnWidth')"></div>
            </th>
            <!-- 数据列 -->
            <th
                v-for="column in visibleColumns"
                :key="column.key"
                class="table-column"
                :style="{ width: column.width }"
            >
              <span style="pointer-events:none; user-select:none;">{{ colLabel(column) }}</span>
              <div
                  class="resize-handle"
                  @mousedown.stop="onResizeStart($event, tableColumns.indexOf(column))"
                  :title="$t('common.dragColumnWidth')"
              ></div>
            </th>
            <!-- 列设置 -->
            <th class="column-setting-th">
              <button class="column-setting-btn" @click.stop="showColumnMenu = !showColumnMenu" :title="$t('common.columnSettings')">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="12" cy="12" r="3"/>
                  <path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/>
                </svg>
              </button>
              <div v-show="showColumnMenu" class="column-setting-menu" @click.stop>
                <div class="column-setting-title">{{ $t('common.showColumns') }}</div>
                <label v-for="col in tableColumns" :key="col.key" class="column-setting-item">
                  <input type="checkbox" v-model="col.visible" />
                  <span>{{ colLabel(col) }}</span>
                </label>
              </div>
            </th>
          </tr>
          </thead>
          <tbody class="table-body">
          <!-- 虚拟滚动顶部占位 -->
          <tr v-if="virtualInfo.offsetTop > 0" :style="{ height: virtualInfo.offsetTop + 'px' }" aria-hidden="true">
            <td :colspan="visibleColumns.length + 2" style="padding:0;border:none;"></td>
          </tr>
          <!-- 可见行 -->
          <tr
              v-for="(item, index) in virtualRows"
              :key="item.IdeTraffic"
              :data-ide="item.IdeTraffic"
              class="table-row"
              :class="{
                'row-hover': hoverRow === item.IdeTraffic,
                'row-selected': isRowHighlighted(item.IdeTraffic),
                'row-mark-high': item.AuthzMark === 'high',
                'row-mark-low': item.AuthzMark === 'low',
                'row-crawl': isAutoCrawlRow(item)
              }"
              style="cursor:pointer; height:33px;"
              :title="$t('common.clickForDetail')"
              @mouseover="hoverRow = item.IdeTraffic"
              @mouseleave="hoverRow = null"
              @mousedown.shift.prevent
              @click="onRowClick($event, item.IdeTraffic)"
          >
            <td class="checkbox-cell" :style="{ width: checkboxColWidth + 'px' }">
              <input type="checkbox" v-model="item.Selected" @click.stop />
              <span class="row-number">{{ virtualInfo.startIdx + index + 1  }}</span>
            </td>
            <td v-for="column in visibleColumns" :key="column.key" class="data-cell">
                <span v-if="column.key === 'StatusCode'" :class="statusCodeClass(item.StatusCode)">
                  {{ item[column.key] }}
                </span>
              <!-- 2026-10-15 标记列：高/低权限账号标记（右键「标记」写入，供后续自动越权测试）；
                   2026-10-21：同一列再显示「根域名」胶囊（右键「标记为根域名」写入，供 single-domain POC 拼接）。
                   两个标记互相独立，可同时出现在一行；都未标记时不渲染任何胶囊（保持表格清爽）。 -->
              <span v-else-if="column.key === 'AuthzMark'" class="mark-cell-group">
                <span
                    v-if="item.AuthzMark"
                    class="authz-mark-cell"
                    :class="authzMarkClass(item.AuthzMark)"
                    :title="authzMarkCellTitle(item.AuthzMark)"
                >{{ authzMarkText(item.AuthzMark) }}</span>
                <span
                    v-if="item.RootDomainMark"
                    class="authz-mark-cell authz-mark-root"
                    :title="rootDomainMarkCellTitle(item)"
                >{{ rootDomainMarkText() }}</span>
              </span>
              <!-- 2026-10-23 自动化爬虫来源标识：IdeTraffic 以 capCrawl- 前缀开头的行
                   是扫描节点自动化爬虫发现并回传的地址（默认已勾选进扫描目标）。 -->
              <span v-else-if="column.key === 'Domain'" class="domain-cell-group">
                <span>{{ item[column.key] }}</span>
                <span
                    v-if="isAutoCrawlRow(item)"
                    class="authz-mark-cell authz-mark-crawl"
                    :title="$t('common.autoCrawlBadgeTip')"
                >{{ $t('common.autoCrawlBadge') }}</span>
              </span>
              <template v-else>{{ item[column.key] }}</template>
            </td>
            <td style="width:36px;"></td>
          </tr>
          <!-- 虚拟滚动底部占位 -->
          <tr :style="{ height: (virtualInfo.totalHeight - virtualInfo.offsetTop - virtualRows.length * ITEM_HEIGHT) + 'px' }" aria-hidden="true">
            <td :colspan="visibleColumns.length + 2" style="padding:0;border:none;"></td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- 表格/编辑器 拖拽分割条 -->
    <div class="resize-divider" @mousedown="startDrag">
      <div class="divider-handle"></div>
    </div>

    <!-- 请求/响应选项卡导航 -->
    <nav class="sub-navigation">
      <div class="sub-tabs">

        <template v-if="!isSplitView">
          <!-- 请求 tab -->
          <button class="sub-tab" :class="{ active: activeTab === 'request' }" @click="setActiveTab('request')">
            <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/>
            </svg>
            {{ $t('common.requestContent') }}
          </button>
          <!-- 响应 tab -->
          <button class="sub-tab" :class="{ active: activeTab === 'response' }" @click="setActiveTab('response')">
            <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="16 16 12 20 8 16"/><line x1="12" y1="4" x2="12" y2="20"/>
            </svg>
            {{ $t('common.responseContent') }}
          </button>

          <!-- 请求侧工具按钮 -->
          <template v-if="activeTab === 'request'">
            <button class="sub-tab" :class="{ active: requestViewMode === 'hex' }" style="margin-left:6px;font-size:11px;" :title="$t('common.toggleHex')" @click="toggleRequestHex">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="2" y="3" width="20" height="14" rx="2"/>
                <line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>
              </svg>
              Hex
            </button>
            <button class="sub-tab sub-tab-render" :class="{ active: requestViewMode === 'render' }" style="margin-left:4px;font-size:11px;" :title="$t('common.renderRequestBody')" @click="toggleRequestRender">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="2" y="3" width="20" height="14" rx="2"/>
                <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
              </svg>
              {{ $t('common.render') }}
            </button>
            <div v-if="currentRow && currentRow.IsRequestModified" class="select-wrapper" style="margin-left:4px;align-self:center;">
              <select v-model="requestMode" class="form-select" style="min-width:160px;height:28px;font-size:12px;" @change="updateRequestEditor">
                <option value="modified">{{ $t('common.modifiedRequest') }}</option>
                <option value="original">{{ $t('common.rawRequest') }}</option>
              </select>
              <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                <polyline points="6 9 12 15 18 9"/>
              </svg>
            </div>
          </template>

          <!-- 响应侧工具按钮 -->
          <template v-if="activeTab === 'response'">
            <button class="sub-tab" :class="{ active: responseViewMode === 'hex' }" style="margin-left:6px;font-size:11px;" :title="$t('common.toggleHex')" @click="toggleResponseHex">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="2" y="3" width="20" height="14" rx="2"/>
                <line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>
              </svg>
              Hex
            </button>
            <button class="sub-tab sub-tab-render" :class="{ active: responseViewMode === 'render' }" style="margin-left:4px;font-size:11px;" :title="$t('common.renderResponseBody')" @click="toggleResponseRender">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="2" y="3" width="20" height="14" rx="2"/>
                <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
              </svg>
              {{ $t('common.render') }}
            </button>
            <div v-if="currentRow && currentRow.IsResponseModified" class="select-wrapper" style="margin-left:4px;align-self:center;">
              <select v-model="responseMode" class="form-select" style="min-width:160px;height:28px;font-size:12px;" @change="updateResponseEditor">
                <option value="modified">{{ $t('common.modifiedResponse') }}</option>
                <option value="original">{{ $t('common.rawResponse') }}</option>
              </select>
              <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                <polyline points="6 9 12 15 18 9"/>
              </svg>
            </div>
            <!-- 响应超过捕获上限（1MB）转流式转发的截断标记（2026-11-12，见 3.1080）：
                 真实完整字节已实时回给浏览器，这里只是截断预览 -->
            <span v-if="currentRow && currentRow.RespTruncated" class="resp-streamed-tip"
                  :title="$t('common.respStreamedTip')">⚡ {{ $t('common.respStreamedBadge') }}</span>
            <!-- 畸形 / 走私类请求原样透传标记（2026-12-27）：网关按原始字节隧道转发并整段录制，
                 匹配替换 / 自定义头 / 拦截面板对它不生效；悬停显示触发原因 -->
            <span v-if="currentRow && currentRow.RawRelayed" class="resp-streamed-tip"
                  :title="$t('common.rawRelayedTip') + ($t('common.rawRelayedReason') ? ' [' + $t('common.rawRelayedReason') + ': ' + (currentRow.RawRelayReason || '-') + ']' : '')">🔀 {{ $t('common.rawRelayedBadge') }}</span>
          </template>
        </template>

        <!-- 分屏模式标题行 -->
        <template v-else>
          <span class="split-pane-label">{{ $t('common.requestContent') }}</span>
          <button class="sub-tab" :class="{ active: requestViewMode === 'hex' }" style="font-size:11px;" :title="$t('common.requestHex')" @click="toggleRequestHex">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/>
              <line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>
            </svg>
            Hex
          </button>
          <button class="sub-tab sub-tab-render" :class="{ active: requestViewMode === 'render' }" style="margin-left:4px;font-size:11px;" @click="toggleRequestRender">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/>
              <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
            </svg>
            {{ $t('common.render') }}
          </button>
          <div v-if="currentRow && currentRow.IsRequestModified" class="select-wrapper" style="align-self:center;margin-left:4px;">
            <select v-model="requestMode" class="form-select" style="min-width:150px;height:28px;font-size:12px;" @change="updateRequestEditor">
              <option value="modified">{{ $t('common.modifiedRequest') }}</option>
              <option value="original">{{ $t('common.rawRequest') }}</option>
            </select>
            <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline points="6 9 12 15 18 9"/>
            </svg>
          </div>

          <div style="flex:1;"></div>

          <span class="split-pane-label">{{ $t('common.responseContent') }}</span>
          <button class="sub-tab" :class="{ active: responseViewMode === 'hex' }" style="font-size:11px;" :title="$t('common.responseHex')" @click="toggleResponseHex">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/>
              <line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>
            </svg>
            Hex
          </button>
          <button class="sub-tab sub-tab-render" :class="{ active: responseViewMode === 'render' }" style="margin-left:4px;font-size:11px;" @click="toggleResponseRender">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/>
              <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
            </svg>
            {{ $t('common.render') }}
          </button>
          <div v-if="currentRow && currentRow.IsResponseModified" class="select-wrapper" style="align-self:center;margin-left:4px;">
            <select v-model="responseMode" class="form-select" style="min-width:150px;height:28px;font-size:12px;" @change="updateResponseEditor">
              <option value="modified">{{ $t('common.modifiedResponse') }}</option>
              <option value="original">{{ $t('common.rawResponse') }}</option>
            </select>
            <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline points="6 9 12 15 18 9"/>
            </svg>
          </div>
        </template>

        <!-- 分屏切换按钮（始终在最右） -->
        <button
            class="sub-tab"
            :class="{ active: isSplitView }"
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

    <!-- 内容编辑区域 -->
    <div
        class="content-editor"
        :class="isSplitView ? 'content-editor-split' : 'content-editor-single'"
        :style="{ height: inputAreaHeight + 'px' }"
    >
      <!-- 请求编辑器 pane -->
      <div class="editor-pane" :class="{ 'pane-hidden': !isSplitView && activeTab !== 'request' }" :style="isSplitView ? { flex: leftPaneFlex } : {}">
        <div class="editor-wrapper">
          <PacketLoadingBar :loading="reqLoading" />
          <!-- 普通文本编辑器 -->
          <textarea ref="editorElement1" :style="{ display: requestViewMode === 'normal' ? 'block' : 'none' }"></textarea>
          <!-- Hex 编辑器 -->
          <HexEditor v-if="requestViewMode === 'hex'"
                     ref="hexEditor1Ref"
                     :rawBytes="requestBytes"
          style="height:100%;position:absolute;inset:0;"
          @change="onHex1Change" />
          <!-- 渲染 iframe -->
          <div v-if="requestViewMode === 'render'" class="render-pane-inner">
            <!-- 渲染查找条（2026-12-27）：iframe 内 Ctrl+F / 右键「查找」拉起 -->
            <div v-if="renderFind.side === 'request'" class="render-find-bar" @mousedown.prevent>
              <svg class="render-find-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><line x1="21" y1="21" x2="16.5" y2="16.5"/></svg>
              <input
                  ref="renderFindInput"
                  v-model="renderFind.query"
                  class="render-find-input"
                  :class="{ 'render-find-miss': renderFind.query && !renderFind.hit }"
                  :placeholder="$t('common.Ph.find')"
                  @keydown.enter.prevent="runRenderFind($event.shiftKey)"
                  @keydown.esc.prevent="closeRenderFind"
              />
              <button class="render-find-btn" type="button" :title="$t('common.prevShiftEnter')" @click="runRenderFind(true)">↑</button>
              <button class="render-find-btn" type="button" :title="$t('common.nextEnter')" @click="runRenderFind(false)">↓</button>
              <span v-if="renderFind.query && !renderFind.hit" class="render-find-none">{{ $t('common.findNoMatch') }}</span>
              <button class="render-find-btn" type="button" :title="$t('common.cancel')" @click="closeRenderFind">✕</button>
            </div>
            <iframe
                v-if="requestViewMode === 'render'"
                :key="(currentRow?.IdeTraffic || '') + '|req-render'"
                ref="renderFrameReq"
                :srcdoc="requestRenderHtml"
                class="render-pane-iframe"
                sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-top-navigation-by-user-activation"
                @load="onRenderFrameLoad($event, 'request')"
            />
            <div v-if="!requestText" class="render-pane-empty">
              <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.2" opacity="0.35">
                <rect x="2" y="3" width="20" height="14" rx="2"/>
                <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
              </svg>
              <span>{{ $t('common.noContent') }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- 竖向分割条 -->
      <div v-show="isSplitView" class="split-divider-vertical" @mousedown.prevent="startHorizontalDrag"></div>

      <!-- 响应编辑器 pane -->
      <div class="editor-pane" :class="{ 'pane-hidden': !isSplitView && activeTab !== 'response' }" :style="isSplitView ? { flex: rightPaneFlex } : {}">
        <div class="editor-wrapper">
          <PacketLoadingBar :loading="resLoading" />
          <!-- 普通文本编辑器 -->
          <textarea ref="editorElement2" :style="{ display: responseViewMode === 'normal' ? 'block' : 'none' }"></textarea>
          <!-- Hex 编辑器 -->
          <HexEditor v-if="responseViewMode === 'hex'"
                     ref="hexEditor2Ref"
                     :rawBytes="responseBytes"
          style="height:100%;position:absolute;inset:0;"
          @change="onHex2Change" />
          <!-- 渲染 iframe -->
          <div v-if="responseViewMode === 'render'" class="render-pane-inner">
            <!-- 渲染查找条（2026-12-27）：iframe 内 Ctrl+F / 右键「查找」拉起 -->
            <div v-if="renderFind.side === 'response'" class="render-find-bar" @mousedown.prevent>
              <svg class="render-find-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><line x1="21" y1="21" x2="16.5" y2="16.5"/></svg>
              <input
                  ref="renderFindInput"
                  v-model="renderFind.query"
                  class="render-find-input"
                  :class="{ 'render-find-miss': renderFind.query && !renderFind.hit }"
                  :placeholder="$t('common.Ph.find')"
                  @keydown.enter.prevent="runRenderFind($event.shiftKey)"
                  @keydown.esc.prevent="closeRenderFind"
              />
              <button class="render-find-btn" type="button" :title="$t('common.prevShiftEnter')" @click="runRenderFind(true)">↑</button>
              <button class="render-find-btn" type="button" :title="$t('common.nextEnter')" @click="runRenderFind(false)">↓</button>
              <span v-if="renderFind.query && !renderFind.hit" class="render-find-none">{{ $t('common.findNoMatch') }}</span>
              <button class="render-find-btn" type="button" :title="$t('common.cancel')" @click="closeRenderFind">✕</button>
            </div>
            <iframe
                v-if="responseViewMode === 'render'"
                :key="(currentRow?.IdeTraffic || '') + '|resp-render'"
                ref="renderFrameRes"
                :srcdoc="responseRenderHtml"
                class="render-pane-iframe"
                sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-top-navigation-by-user-activation"
                @load="onRenderFrameLoad($event, 'response')"
            />
<!--            <iframe
                ref="renderIframe2Ref"
                class="render-pane-iframe"
                sandbox="allow-scripts allow-same-origin allow-forms allow-popups"
                :srcdoc="responseRenderHtml"
                title="响应体渲染预览"
            ></iframe>-->
            <div v-if="!responseText" class="render-pane-empty">
              <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.2" opacity="0.35">
                <rect x="2" y="3" width="20" height="14" rx="2"/>
                <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
              </svg>
              <span>{{ $t('common.noContent') }}</span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 底部状态栏（2026-11-28 统一组件）：状态/耗时/响应/最后请求时间 + 本包本侧编码胶囊
         （编码从「请求内容/响应内容」tab 旁迁到这里；点击改这一侧编码，优先级高于「设置>页面编码」，
         弹层空间不足自动上浮）。RequestAt 为 Go 侧推送的请求发起毫秒时间戳。 -->
    <PacketStatusBar
        boxed
        :status="currentRow?.StatusCode"
        :elapsed-ms="Number(currentRow?.ElapsedMs) || null"
        :response-size="Number(currentRow?.ResponseLength) || null"
        :last-request-at="Number(currentRow?.RequestAt) || ''"
    >
      <template #extra>
        <span class="statusbar-charset">
          {{ $t('common.charsetSideRequest') }}
          <CharsetBadge
              :charset="requestCharsetShown"
              :value="requestCharsetOverride"
              editable
              :title="$t('common.charsetTipRequest')"
              @change="onCharsetPick('request', $event)"
          />
        </span>
        <span class="statusbar-charset">
          {{ $t('common.charsetSideResponse') }}
          <CharsetBadge
              :charset="responseCharsetShown"
              :value="responseCharsetOverride"
              editable
              :title="$t('common.charsetTipResponse')"
              @change="onCharsetPick('response', $event)"
          />
        </span>
      </template>
      <template #end>
        <span v-if="currentRow" class="statusbar-url" :title="currentRow.URL || currentRow.Domain">{{ currentRow.URL || currentRow.Domain }}</span>
      </template>
    </PacketStatusBar>

    <!-- ===== 右键主菜单 ===== -->
    <div v-show="contextMenuVisible" class="context-menu" :style="{ top: menuY + 'px', left: menuX + 'px' }" @click.stop v-ctx-fit>
      <ul class="menu-list">
        <li class="menu-item" @click="exportURL">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>
          {{ $t('common.bulkImportUrl') }}
        </li>
            <!-- 批量导出，hover 展开二级菜单 -->
            <li class="menu-item menu-item-has-sub"
                @mouseenter="onExportSubMenuEnter($event)"
                @mouseleave="onExportSubMenuLeave">
              <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none"
                  stroke="currentColor" stroke-width="2">
                <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>
                <polyline points="7 10 12 15 17 10"/>
                <line x1="12" y1="15" x2="12" y2="3"/>
              </svg>
              {{ $t('common.bulkExportSelected') }}
              <svg style="margin-left:auto;" width="10" height="10" viewBox="0 0 24 24"
                  fill="none" stroke="currentColor" stroke-width="2">
                <polyline points="9 18 15 12 9 6"/>
              </svg>
            </li>
        <!-- 2026-10-20：删除「开始任务 / 打开任务 / 导出任务」三个占位菜单项——
             点击只关闭菜单、没有任何实际功能，用户实测为“假入口”。 -->
        <li class="menu-divider"></li><!--分割线-->
        <li class="menu-item" @click="ReRequest">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
          {{ $t('common.reRequest') }}
        </li>
        <li class="menu-divider"></li><!--分割线-->
        <li class="menu-item" @click="copyHighlightedRows">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>
            <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
          </svg>
          {{ $t('common.copySelectedRows') }}
        </li>
        <li class="menu-item" @click="copyUrl">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>
            <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
          </svg>
          {{ $t('common.copyUrl') }}
        </li>
        <li class="menu-item" @click="openUrl">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"></path>
            <polyline points="15 3 21 3 21 9"></polyline>
            <line x1="10" y1="14" x2="21" y2="3"></line>
          </svg>
           {{ $t('common.openUrl') }}
        </li>
        <li class="menu-divider"></li><!--分割线-->

        <li class="menu-item" @click="sendRowToReplay">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/></svg>
          {{ $t('common.sendToReplay') }}
        </li>
        <li class="menu-item" @click="sendRowToBrute">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>
          {{ $t('common.sendToBrute') }}
        </li>
        <!-- 透传到... (hover 触发 fixed 二级菜单) -->
        <li class="menu-item menu-item-has-sub" @mouseenter="onSubMenuEnter($event)" @mouseleave="onSubMenuLeave">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/></svg>
          {{ $t('common.forwardTo') }}
          <svg style="margin-left:auto;" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
        </li>
        <li class="menu-divider"></li><!--分割线-->
        <!-- ===== 标记（2026-10-15 新增）：把数据包标为「高权限账号 / 低权限账号」的会话 =====
             用户口径："标记功能是需要直接将勾选的数据包直接进行标记的，后期用于自动越权测试"。
             目标行 = 勾选的数据包（一条都没勾选时退回鼠标右键所在行）。 -->
        <li class="menu-item menu-item-has-sub" @mouseenter="openCtxSub('mark', $event)" @mouseleave="closeCtxSub">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M20.59 13.41l-7.17 7.17a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"/><line x1="7" y1="7" x2="7.01" y2="7"/></svg>
          {{ $t('common.authzMarkSub') }}
          <svg style="margin-left:auto;" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
        </li>
        <!-- ===== 根域名标记（2026-10-21 新增）：把数据包所在 URL 的路径标为网站根目录 =====
             用户口径："有些网站部署的根目录是 http://a.com/pass/，整个应用在 pass/ 路径下才算是网站根目录。
             标记后，测试深度=域名扫描的 POC 拼接到 http://a.com/pass/ + POC 请求 URL；
             同一任务可标记多个 URL，未标记的 URL 仍按主机根拼接。"
             目标行 = 勾选的数据包（一条都没勾选时退回鼠标右键所在行）；整批已标记时再点一次=取消。 -->
        <li class="menu-item" @click="markRootDomainRows()" :title="$t('common.rootDomainMarkTip')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
          {{ $t('common.rootDomainMark') }}
        </li>
        <!-- ===== 筛选（2026-10-15 新增）：按上面的标记过滤表格显示（默认「显示全部包」）===== -->
        <li class="menu-item menu-item-has-sub" @mouseenter="openCtxSub('filter', $event)" @mouseleave="closeCtxSub">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/></svg>
          {{ $t('common.authzFilterSub') }}
          <svg style="margin-left:auto;" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
        </li>
        <li class="menu-divider"></li><!--分割线-->
          <li class="menu-item menu-item-danger" @click="deleteSelected">
            <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="3 6 5 6 21 6"/>
              <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/>
              <path d="M10 11v6"/><path d="M14 11v6"/>
              <line x1="9" y1="6" x2="9" y2="3"/><line x1="15" y1="6" x2="15" y2="3"/>
              <line x1="9" y1="3" x2="15" y2="3"/>
            </svg>
            {{ $t('common.deleteSelected') }}
          </li>
          <li class="menu-item menu-item-danger" @click="clearData">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/><path d="M9 6V4h6v2"/></svg>
          {{ $t('common.clearListData') }}
        </li>
      </ul>
    </div>

    <!-- ===== 透传二级菜单（fixed 独立浮层，不影响一级菜单高度） ===== -->
    <div
        v-show="subMenuVisible"
        class="submenu-fixed"
        :style="{ top: subMenuPos.top + 'px', left: subMenuPos.left + 'px' }"
        @mouseenter="subMenuKeepOpen = true"
        @mouseleave="hideSubMenu"
    >
      <ul class="menu-list">
        <li v-if="!props.GConfig?.GuiScanNode?.length" class="menu-item menu-item-disabled">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
          {{ $t('common.noNodeAvailable') }}
        </li>
        <li
            v-for="node in props.GConfig?.GuiScanNode"
            :key="node.NodeUUID"
            class="menu-item"
            @click.stop="forwardToGuiNode(node)"
        >
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><line x1="8.59" y1="13.51" x2="15.42" y2="17.49"/><line x1="15.41" y1="6.51" x2="8.59" y2="10.49"/></svg>
         {{ node.Hostname }} [{{ node.NodeIP }}]
        </li>
      </ul>
    </div>


    <!-- ===== 批量导出二级菜单 ===== -->
          <div
            v-show="exportSubMenuVisible"
            class="submenu-fixed"
            :style="{ top: exportSubMenuPos.top + 'px', left: exportSubMenuPos.left + 'px' }"
            @mouseenter="exportSubMenuKeepOpen = true"
            @mouseleave="hideExportSubMenu"
          >
            <ul class="menu-list">
              <li class="menu-item" @click="batchExportUrls">
                <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none"
                    stroke="currentColor" stroke-width="2">
                  <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>
                  <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>
                </svg>
                {{ $t('common.exportUrl') }}
              </li>
              <li class="menu-item" @click="batchExportDomains">
                <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none"
                    stroke="currentColor" stroke-width="2">
                  <circle cx="12" cy="12" r="10"/>
                  <line x1="2" y1="12" x2="22" y2="12"/>
                  <path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>
                </svg>
                {{ $t('common.exportDomain') }}
              </li>
              <li class="menu-item" @click="batchExportJson">
                <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none"
                    stroke="currentColor" stroke-width="2">
                  <polyline points="16 18 22 12 16 6"/>
                  <polyline points="8 6 2 12 8 18"/>
                </svg>
                {{ $t('common.exportVisibleFieldsJson') }}
              </li>
              <li class="menu-item" @click="batchExportRawJson">
                <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none"
                     stroke="currentColor" stroke-width="2">
                  <polyline points="16 18 22 12 16 6"/>
                  <polyline points="8 6 2 12 8 18"/>
                </svg>
                {{ $t('common.exportAllFieldsJson') }}
              </li>
              <!-- 导出为 XLSX（2026-12-14）：表格查看/交付用；四列 Domain/URL/Method/Title，
                   能被本列表的「批量导入URL」原样导入回来（Domain+URL 是抓包口径） -->
              <li class="menu-item" @click="batchExportXlsx">
                <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none"
                     stroke="currentColor" stroke-width="2">
                  <rect x="3" y="3" width="18" height="18" rx="2"/>
                  <line x1="3" y1="9" x2="21" y2="9"/>
                  <line x1="3" y1="15" x2="21" y2="15"/>
                  <line x1="9" y1="3" x2="9" y2="21"/>
                </svg>
                {{ $t('common.exportXlsx') }}
              </li>
            </ul>
          </div>

    <!-- ===== 标记二级菜单（2026-10-15 新增；2026-10-16 加反选与「取消全部标记」）=====
         与上面两个二级菜单同款「fixed 独立浮层」（脱离一级菜单 DOM，避免撑高一级菜单）。
         作用于**勾选的数据包**；一条都没勾选时退回鼠标右键所在行（未勾选也没右键行则提示）。
         高/低权限两项**支持反选**：整批已是该角色时再点一次=取消（title 里写明，避免用户猜不到）。 -->
    <div
        v-show="ctxSub.which === 'mark'"
        class="submenu-fixed"
        :style="{ top: ctxSub.top + 'px', left: ctxSub.left + 'px' }"
        @mouseenter="ctxSubKeepOpen = true"
        @mouseleave="closeCtxSub"
    >
      <ul class="menu-list">
        <li class="menu-item" @click="markCheckedRows('high')" :title="$t('common.authzMarkHighTip')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
          {{ $t('common.authzMarkHigh') }}
        </li>
        <li class="menu-item" @click="markCheckedRows('low')" :title="$t('common.authzMarkLowTip')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/></svg>
          {{ $t('common.authzMarkLow') }}
        </li>
        <li class="menu-divider"></li>
        <li class="menu-item" @click="clearAllMarks()" :title="$t('common.authzMarkClearAllTip')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M20.59 13.41l-7.17 7.17a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"/><line x1="7" y1="7" x2="7.01" y2="7"/><line x1="3" y1="3" x2="21" y2="21"/></svg>
          {{ $t('common.authzMarkClearAll') }}
        </li>
        <li class="menu-item" @click="markCheckedRows('')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="15" y1="9" x2="9" y2="15"/><line x1="9" y1="9" x2="15" y2="15"/></svg>
          {{ $t('common.authzMarkClear') }}
        </li>
      </ul>
    </div>

    <!-- ===== 筛选二级菜单（2026-10-15 新增）：按「标记」过滤表格显示 =====
         默认「显示全部包」= 标记与未标记都显示（与用户口径一致）；当前生效项右侧打勾。 -->
    <div
        v-show="ctxSub.which === 'filter'"
        class="submenu-fixed"
        :style="{ top: ctxSub.top + 'px', left: ctxSub.left + 'px' }"
        @mouseenter="ctxSubKeepOpen = true"
        @mouseleave="closeCtxSub"
    >
      <ul class="menu-list">
        <li class="menu-item" :class="{ 'menu-item-checked': markFilter === 'unmarked' }" @click="setMarkFilter('unmarked')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="18" height="18" rx="2"/></svg>
          {{ $t('common.authzFilterUnmarked') }}
        </li>
        <li class="menu-item" :class="{ 'menu-item-checked': markFilter === 'high' }" @click="setMarkFilter('high')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
          {{ $t('common.authzFilterHigh') }}
        </li>
        <li class="menu-item" :class="{ 'menu-item-checked': markFilter === 'low' }" @click="setMarkFilter('low')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/></svg>
          {{ $t('common.authzFilterLow') }}
        </li>
        <li class="menu-divider"></li>
        <li class="menu-item" :class="{ 'menu-item-checked': markFilter === 'all' }" @click="setMarkFilter('all')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>
          {{ $t('common.authzFilterAll') }}
        </li>
      </ul>
    </div>

    <!-- ===== 编辑器右键菜单（3.567：标准编辑动作 + 既有领域动作）
         ★ 容器必须 `@mousedown.prevent`：否则点菜单会先让 CodeMirror 失焦、选区消失，
           「剪切 / 复制」就作用不到用户刚选的内容。
         ★ 不要用 @mouseleave 关菜单（2026-11-01）：指针从右键点滑向菜单/二级浮层时
           一旦扫过菜单边缘（视口收口平移后尤其常见）整单就没了 —— 外部点击关闭由
           handleClickOutside（document click）负责，与 InterceptTab 同一口径。 ===== -->
    <div v-if="ctxMenu.show" ref="editorCtxMenuEl" class="context-menu" :style="{ top: ctxMenu.y + 'px', left: ctxMenu.x + 'px', zIndex: 9999 }" @mousedown.prevent v-ctx-fit>
      <ul class="menu-list">
        <template v-for="it in ctxEditItems" :key="'ed-' + it.key">
          <li v-if="it.dividerBefore" class="menu-sep"></li>
          <li class="menu-item" :class="{ 'menu-item-disabled': it.disabled }" @click="pickCtxEditItem(it)">
            {{ it.label }}<span v-if="it.keys" class="menu-key">{{ it.keys }}</span>
          </li>
        </template>
        <li class="menu-sep"></li>
        <!-- 2026-12-27：「格式化 Json」移到「全选」分隔条正下方（用户需求），再点一次 = 还原；
             「查找」给不知道 Ctrl+F 的用户一个可见入口（渲染视图里同样生效） -->
        <li v-if="isJsonFormatVisible" class="menu-item" @click="ctxFormatJson">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><rect x="8" y="2" width="8" height="4" rx="1" ry="1"/></svg>
          {{ ctxJsonLabel }}
        </li>
        <li class="menu-item" @click="ctxFind">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><line x1="21" y1="21" x2="16.5" y2="16.5"/></svg>
          {{ $t('common.find') }}<span class="menu-key">Ctrl+F</span>
        </li>
        <li class="menu-sep"></li>
        <li class="menu-item" @click="sendCurrentRowToReplay">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/></svg>
          {{ $t('common.sendToReplay') }}
        </li>
        <li class="menu-item" @click="sendCurrentRowToBrute">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>
          {{ $t('common.sendToBrute') }}
        </li>
        <li v-if="!isJsonFormatVisible" class="menu-item" @click="ctxPasteHex">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><rect x="8" y="2" width="8" height="4" rx="1" ry="1"/></svg>
          {{ $t('common.pasteAsHex') }}
        </li>
        <li class="menu-item" @click="ctxClose">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          {{ $t('common.cancel') }}
        </li>
      </ul>
    </div>

  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, computed, onMounted, onUnmounted, onBeforeUnmount, watch, toRaw, nextTick } from 'vue'
import { useHttpEditor } from '@/components/js/useHttpEditor'
// 3.567：报文框标准编辑动作（撤销/剪切/复制/粘贴/全选）的唯一实现
import { buildEditMenuItems, preparePacketContextMenu } from '@/components/js/utils/httpEditMenu.ts'
// 报文框右键「编码/解码」二级菜单（自动识别/Base64/URL/Hex/位运算/HASH…，
// 算法与「编码解码」模块同源；替换选区走 CodeMirror 原生撤销栈，Ctrl+Z 可还原）
import { attachPacketCodecRows, detachPacketCodecRows } from '@/components/js/utils/packetCodecMenu.ts'
import HexEditor from '@/components/js/HexEditor.vue'
import PacketLoadingBar from '@/components/common/PacketLoadingBar.vue'
import { usePacketSideLoading } from '@/components/js/utils/packetLoading'
import { $alert } from '@/components/js/utils/alert'
import { eventBus }  from '@/components/js/utils/eventBus';
import { sendPacketToBrute } from '@/components/js/utils/bruteSend';
import { filterTrafficList } from '@/components/js/trafficFilter'
import { readFileBytes } from '@/components/js/fileOperations'
import { buildRenderHtmlFromText, escapeHtml, joinUrl } from '@/components/js/htmlProcessor'
import {
  base64ToUtf8,
  Log
} from "@/components/js/tools";
import {
  buildXlsx,
  canonicalFullUrl,
  canonicalJoin,
  formatUrlParts,
  parseImportedFile,
  rowsToCsv,
  sniffImportKind,
  type ExportColumn,
  type ImportFileKind,
  type ImportedUrlRecord,
} from '@/components/js/utils/urlImport'
import { pageEncoding } from '@/components/js/utils/pageEncoding'
import { decodePacketInWorker } from '@/components/js/utils/packetCodecClient.ts'
import { resolvePacketCharset, decodePacketTextSync, learnCharsetFromPacket, isExplicitCharset, packetBodyBase64 } from '@/components/js/utils/packetCharset'
import CharsetBadge from '@/components/common/CharsetBadge.vue'
import PacketStatusBar from '@/components/common/PacketStatusBar.vue'

const { t } = useI18n()

// 完整报文解码放 Worker；超 2MB 分块插入编辑器，界面不卡死
const PROGRESSIVE_MIN_CHARS = 2 * 1024 * 1024
async function applyDecodedToEditor(
    api: any,
    b64: string,
    encoding: string,
    host?: string,
    side?: 'request' | 'response',
    localCharset?: string,
    /** 2026-11-28 竞态修复：Worker 解码返回后、写编辑器前再查一次装载序号，过期结果直接丢弃 */
    isStale?: () => boolean,
    /** 2026-12-15：发起装载时的行快照，解码成功后写入该行的已解码缓存（切页签零延迟回放用） */
    snapshotRow?: any,
): Promise<void> {
  // localCharset（本包本侧显式编码）优先级高于全局页面编码，见 decodePacketInWorker 说明
  const r = await decodePacketInWorker(b64, { encoding: encoding || pageEncoding.value, charset: localCharset, host, side })
  if (isStale?.()) return
  // 缓存本次解码结果：键取**发起时装载的行快照**（不能用 currentRow——await 期间可能已切到别的行）。
  // 注意 side 在两个调用点分别是 'request' / 'response'，恒有值。
  if (snapshotRow && side) {
    const entry = { key: packetCacheKey(snapshotRow, side), text: r.text }
    if (side === 'response') decodedResCache = entry
    else decodedReqCache = entry
  }
  if (r.text.length > PROGRESSIVE_MIN_CHARS) await api?.setValueProgressive?.(r.text)
  else api?.setValue(r.text)
}

// ================================================================
// Props & Emits
// ================================================================
const props = defineProps<{
  cn: any,
  HttpTaskListTableData: any[],
  GConfig: any,
  filterSettings: any,
  webTaskConf: any
}>()

const emit = defineEmits<{
(e: 'openFilter'): void
    (e: 'sendToReplayWebsocket', v: any): void
    (e: 'sendToReplaySSE', v: any): void
    (e: 'rowSelected', v: any): void
}>()

// ================================================================
// 语言包
// ================================================================
const cn = computed(() => props.cn)

// 鼠标拖动锁
const draggingType = ref<'vertical' | 'horizontal' | 'column' | null>(null)

// ================================================================
// 过滤数据（computed，依赖原始数组 + filterSettings + 标记筛选）
// ================================================================
// filteredData = 既有「过滤器（FilterModal / 黑白名单）」的结果
const filteredData = ref<any[]>([])

// 标记筛选（2026-10-15 新增）：右键「筛选」二级菜单切换，**默认 all = 显示全部包**
//   all      显示全部包（标记 + 未标记，默认）
//   unmarked 仅显示未被标记数据包
//   high     仅显示高权限账号包
//   low      仅显示低权限包
const markFilter = ref<'all' | 'unmarked' | 'high' | 'low'>('all')

// displayData = filteredData 再叠一层标记筛选。保持为 computed：
// ① 既有调用点（虚拟滚动/导出/删除/全选）读到的仍是 displayData.value，无需逐个改；
// ② 标记写入行对象（AuthzMark）后自动重算，无需手动触发 applyFilter。
const displayData = computed<any[]>(() => {
  const list = filteredData.value || []
  switch (markFilter.value) {
    case 'unmarked': return list.filter((r: any) => !r.AuthzMark)
    case 'high':     return list.filter((r: any) => r.AuthzMark === 'high')
    case 'low':      return list.filter((r: any) => r.AuthzMark === 'low')
    default:         return list
  }
})

// 统一的过滤函数
function applyFilter(): void {
  const settings = JSON.parse(JSON.stringify(props.filterSettings))
  console.log("过滤规则settings:", settings)

  if (!settings || Object.keys(settings).length === 0) {
    filteredData.value = props.HttpTaskListTableData
    return
  }

  filteredData.value = filterTrafficList(
      props.HttpTaskListTableData,
      props.webTaskConf,
      settings
  )
}

// ================================================================
// 虚拟滚动常量
// ================================================================
const ITEM_HEIGHT = 33
const BUFFER = 10

// ================================================================
// 列配置
// ================================================================
const checkboxColWidth = ref<number>(80)
const showColumnMenu = ref<boolean>(false)
const isResizing = ref<boolean>(false)
const resizingColumnIndex = ref<number>(-1)
const startX = ref<number>(0)
const startWidth = ref<number>(0)

// ── 批量导出二级菜单 ──
const exportSubMenuVisible = ref<boolean>(false)
const exportSubMenuKeepOpen = ref<boolean>(false)
const exportSubMenuPos = reactive<{ top: number, left: number }>({ top: 0, left: 0 })
let exportSubMenuTimer: any = null

const tableColumns = reactive<any[]>([
  { key: 'Domain', label: 'Domain', width: '150px', visible: true },
  { key: 'URL', label: 'URL', width: '250px', visible: true },
  { key: 'Method', label: 'Method', width: '70px', visible: true },
  { key: 'Title', label: 'Title', width: '180px', visible: true },
  { key: 'StatusCode', label: 'Status', width: '70px', visible: true },
  // 2026-10-15 新增：标记列（高权限账号/低权限账号，右键「标记」写入，供后续自动越权测试）。
  // 文案走 i18n（labelKey）——其余列是 Domain/URL 这类**字段名/缩写**，不进语言包；
  // 本列是自然语言（标记 / Mark），必须双语。
  // 2026-10-21：同一列可能同时显示「高/低权限」与「根域名」两个胶囊，宽度放宽到 130px（仍可拖动调整）
  { key: 'AuthzMark', labelKey: 'common.authzMarkCol', width: '130px', visible: true },
  { key: 'ReqMIME', label: 'ReqMIME', width: '80px', visible: true },
  { key: 'ResMIME', label: 'ResMIME', width: '80px', visible: true },
  { key: 'RequestLength', label: 'Req(B)', width: '70px', visible: true },
  { key: 'ResponseLength', label: 'Resp(B)', width: '70px', visible: true },
  { key: 'TLS', label: 'TLS', width: '80px', visible: true },
  { key: 'RemoteIp', label: 'RemoteIP', width: '130px', visible: true },
  { key: 'ElapsedMs', label: 'Time(ms)', width: '90px', visible: true },
  { key: 'Proto', label: 'Proto', width: '80px', visible: false },
])

const visibleColumns = computed(() => tableColumns.filter(c => c.visible))

// 列标题解析：有 labelKey 的列走语言包（本表只有新增的「标记」列），其余沿用字面 label
const colLabel = (col: any): string => (col?.labelKey ? t(col.labelKey) : (col?.label ?? ''))

// ================================================================
// 标记（高/低权限账号）与按标记筛选（2026-10-15 新增）
// ================================================================
// 语义（用户口径）：把某个数据包标成"这条是用**高权限账号**（如管理员）的会话抓到的"/
// "这条是**低权限账号**（如普通用户）的会话" —— 供**后续自动越权测试**用高低两条会话做对比。
// 标记只改行上的 AuthzMark 字段（随任务配置持久化，见 NewWebTask.collectAllPageData 的
// HttpAuthzMarks），**不参与本次扫描的勾选**：勾选决定扫哪些包，标记只描述"这条包是谁的会话"。
type AuthzMarkRole = '' | 'high' | 'low'

// 右键二级菜单（标记 / 筛选）共用一个 fixed 浮层状态：同时只显示一个
const ctxSub = reactive<{ which: null | 'mark' | 'filter', top: number, left: number }>({ which: null, top: 0, left: 0 })
const ctxSubKeepOpen = ref<boolean>(false)
// 右键所在行的数据包标识（一条都没勾选时，标记的兜底目标）
const ctxRowIde = ref<string>('')

function openCtxSub(which: 'mark' | 'filter', event: MouseEvent): void {
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  ctxSub.top = rect.top
  ctxSub.left = rect.right + 2
  ctxSub.which = which
  ctxSubKeepOpen.value = true
}

function closeCtxSub(): void {
  // 与既有二级菜单同款"延迟关闭"：鼠标从一级项移到浮层的过程中不闪断
  setTimeout(() => {
    if (!ctxSubKeepOpen.value) ctxSub.which = null
  }, 120)
  ctxSubKeepOpen.value = false
}

/** 关闭所有右键菜单（点任意菜单项后调用，与既有菜单项行为一致） */
function closeAllMenus(): void {
  contextMenuVisible.value = false
  ctxSub.which = null
  ctxSubKeepOpen.value = false
}

/** 标记文案（短标签，列内胶囊与提示语共用） */
const authzMarkText = (role?: string): string => {
  if (role === 'high') return t('common.authzMarkHighShort')
  if (role === 'low') return t('common.authzMarkLowShort')
  return ''
}

/** 标记胶囊配色 class */
const authzMarkClass = (role?: string): string => (role === 'high' ? 'authz-mark-high' : (role === 'low' ? 'authz-mark-low' : ''))

// ── 自动化爬虫来源标识（2026-10-23）────────────────────────────────────
// 扫描节点自动化爬虫发现并回传的数据包，其 IdeTraffic 固定以 capCrawl- 前缀生成
// （节点侧 conf.UUID("capCrawl-")，见 scanFun/AutoCrawl.go buildFlow），据此判别，
// 不引入新协议字段。这些行默认已勾选进扫描目标，并带「爬虫」胶囊便于与被动流量区分。
/** 该行是否来自自动化爬虫 */
const isAutoCrawlRow = (item?: Record<string, unknown> | null): boolean =>
    String((item as { IdeTraffic?: string } | null)?.IdeTraffic || '').startsWith('capCrawl-')

/** 标记胶囊悬停提示（解释"这条标记意味着什么、什么时候用"） */
const authzMarkCellTitle = (role?: string): string => t('common.authzMarkCellTip', { role: authzMarkText(role) })

// ── 根域名标记（2026-10-21）────────────────────────────────────────────────
// 语义（用户口径）：有些站点整个应用部署在子目录（如 http://a.com/pass/），
// 对「测试深度=域名扫描（single-domain）」的 POC 来说，正确的拼接基址不是
// http://a.com/ 而是 http://a.com/pass/。标记以**数据包标识**为键随任务配置持久化
// （NewWebTask.collectAllPageData 的 HttpRootDomainMarks），扫描节点逐包生效：
// 只影响被标记的行，同一任务里未标记的 URL 仍按主机根拼接。

/** 根域名胶囊文案（短标签） */
const rootDomainMarkText = (): string => t('common.rootDomainMarkShort')

/** 把行 URL 规整为站点根路径：/pass/index.php → /pass/、/pass → /pass/、空 → / */
function normalizeRootPathOfRow(raw: string): string {
  let s = String(raw || '').trim()
  if (!s) return '/'
  // 完整 URL ⇒ 只取 pathname
  if (/^https?:\/\//i.test(s)) {
    try { s = new URL(s).pathname } catch { s = '/' }
  }
  // 去掉 query / fragment（不会成为站点根）
  const cut = s.search(/[?#]/)
  if (cut >= 0) s = s.slice(0, cut)
  if (!s) return '/'
  if (!s.startsWith('/')) s = '/' + s
  // 最后一段像文件名 ⇒ 站点根是它所在目录
  const idx = s.lastIndexOf('/')
  if (idx >= 0) {
    const last = s.slice(idx + 1)
    if (last && last.includes('.')) s = s.slice(0, idx + 1)
  }
  return s.endsWith('/') ? s : s + '/'
}

/** 行的站点根路径（与节点侧 NormalizeRootPath 同口径，仅用于提示展示） */
function rootDomainPathOfRow(row: any): string {
  const raw = String(row?.URL || '').trim() || String(row?.Domain || '').trim()
  return normalizeRootPathOfRow(raw)
}

/** 根域名胶囊悬停提示（带上该行实际会拼接的根路径：优先用已持久化的 RootPath） */
const rootDomainMarkCellTitle = (row: any): string =>
    t('common.rootDomainMarkCellTip', {
      root: String(row?.RootPath || '').trim() || rootDomainPathOfRow(row),
    })

/** 右键「标记为根域名」：勾选行批量标记；整批已标记时再点一次 = 取消。
 *  与高/低权限标记同一套目标行口径（勾选优先，未勾选退回右键所在行），
 *  两者互不干扰（同一行可同时是「高权限」+「根域名」）。 */
function markRootDomainRows(): void {
  closeAllMenus()
  const rows = markTargetRows()
  if (!rows.length) {
    $alert.warning(t('common.tip'), t('common.authzMarkNoSelection'), 3000)
    return
  }
  const allMarked = rows.every((r: any) => !!r.RootDomainMark)
  const next = !allMarked
  rows.forEach((r: any) => {
    r.RootDomainMark = next
    // 标记时把根路径落到行上（任务配置按 IdeTraffic → 路径采集；取消时清空）
    r.RootPath = next ? rootDomainPathOfRow(r) : ''
  })
  if (next) {
    $alert.success(t('common.tip'), t('common.rootDomainMarkDone', { n: rows.length }), 3500)
  } else {
    $alert.info(t('common.tip'), t('common.rootDomainMarkCleared', { n: rows.length }), 2500)
  }
}

// ── URL 去重（2026-10-16 用户口径）──────────────────────────────────────────
// "当标记为低权限账户时需要和高权限账户的 URL 进行去重：高低权限的 URL 一致的情况不需要进行越权测试。"
// 理由：同一 URL 已经在两个会话下各抓过一次，再拿高权限包去换低权限认证重放属于重复测试
// （低权限会话对该 URL 的响应，用户其实已经抓到了）。
//
// 口径（与节点侧检测器 authzURLKey **同一份规则**，两侧不一致会出现"GUI 没让标、节点照样测"）：
//   主机（Domain，忽略 scheme 与大小写）+ 请求目标（URL：path 与 query，**保留 query**、去掉 fragment）。
// 为什么保留 query：`/api/list?type=admin` 与 `/api/list?type=user` 是不同请求目标，
// 拿低权限会话去打 admin 那个仍是有价值的检测，不该因为"path 相同"被丢掉。
const normAuthzHost = (raw?: string): string => {
  let s = String(raw || '').trim().toLowerCase()
  s = s.replace(/^[a-z][a-z0-9+.-]*:\/\//, '') // 去 scheme
  return s.replace(/\/+$/, '')                   // 去结尾斜杠（http://h:80/ 与 http://h:80 视为同主机）
}
const normAuthzTarget = (raw?: string): string => {
  let s = String(raw || '').trim()
  const hash = s.indexOf('#')
  if (hash >= 0) s = s.slice(0, hash) // 去掉 fragment（不会发到服务端）
  return s
}
/** 行的越权去重键：主机 + 请求目标（两者都为空时返回空串，调用方按"无法比较"处理） */
const authzURLKey = (row: any): string => {
  const host = normAuthzHost(row?.Domain)
  const target = normAuthzTarget(row?.URL)
  if (!host && !target) return ''
  return host + target
}

/** 整表里**已标记为高权限**的 URL 键集合（低权限标记时的去重基准）。
 *  范围是整表（props.HttpTaskListTableData）而不是当前可见行：筛选只是显示态度，
 *  "这个 URL 已有高权限包"这件事与当前筛选无关。 */
function highMarkedURLKeys(): Set<string> {
  const keys = new Set<string>()
  const rows: any[] = props.HttpTaskListTableData || []
  rows.forEach((r: any) => {
    if (String(r?.AuthzMark || '') !== 'high') return
    const k = authzURLKey(r)
    if (k) keys.add(k)
  })
  return keys
}

/** 标记的目标行：优先**勾选的数据包**（用户口径："直接将勾选的数据包直接进行标记"）；
 *  一条都没勾选时退回鼠标右键所在行；再没有可标记的行时返回空数组（调用方提示）。 */
function markTargetRows(): any[] {
  const checked = displayData.value.filter((r: any) => r.Selected)
  if (checked.length) return checked
  if (ctxRowIde.value) {
    const row = props.HttpTaskListTableData.find((r: any) => r.IdeTraffic === ctxRowIde.value)
    if (row) return [row]
  }
  return []
}

/** 右键「标记」执行体：role = 'high' | 'low'（点击=标记，**再次点击=取消**）| ''（清除标记，不反选）
 *
 *  反选口径（2026-10-16 用户要求"点一次标记、再点一次取消"）：目标行**全部**已是该角色时，
 *  本次点击视为取消（置空）；只要还有一条不是该角色，就把整批统一置为该角色。
 *  这样"全标 → 再点 → 全取消""混着标 → 点一次 → 全部统一"两种直觉都成立。
 *
 *  低权限标记的 URL 去重（2026-10-16）：标记为 low 时，**URL 已标记为 high 的行直接跳过**
 *  （不给它们打 low 标记）——同 URL 的高低权限包不做越权对比，标了也只是摆设，
 *  跳过并如实告诉用户跳了几条，比"标上但永不参与检测"清楚得多。取消（next=''）不做去重。 */
function markCheckedRows(role: AuthzMarkRole): void {
  closeAllMenus()
  const rows = markTargetRows()
  if (!rows.length) {
    $alert.warning(t('common.tip'), t('common.authzMarkNoSelection'), 3000)
    return
  }
  const allAlreadyRole = rows.every((r: any) => String(r.AuthzMark || '') === role)
  const next: AuthzMarkRole = role && allAlreadyRole ? '' : role

  // 低权限标记：先按"整表已标记为高权限的 URL"去重
  let targets = rows
  let skippedDup = 0
  if (next === 'low') {
    const highs = highMarkedURLKeys()
    targets = rows.filter((r: any) => {
      const k = authzURLKey(r)
      return !(k && highs.has(k))
    })
    skippedDup = rows.length - targets.length
    if (!targets.length) {
      $alert.warning(t('common.tip'), t('common.authzMarkDupAllSkipped', { n: skippedDup }), 3500)
      return
    }
  }

  targets.forEach((r: any) => { r.AuthzMark = next })
  if (!next) {
    // 取消（反选或"清除标记"）：role 非空时说明是反选取消，提示里带上角色名
    if (role) {
      $alert.info(t('common.tip'), t('common.authzMarkUnmarked', { n: rows.length, role: authzMarkText(role) }), 2500)
    } else {
      $alert.info(t('common.tip'), t('common.authzMarkCleared', { n: rows.length }), 2500)
    }
    return
  }
  let msg = t('common.authzMarkDone', { n: targets.length, role: authzMarkText(role) })
  if (skippedDup > 0) msg += t('common.authzMarkDupSkipped', { n: skippedDup })
  $alert.success(t('common.tip'), msg, 3500)
}

/** 右键「标记 > 取消全部标记」：清掉**整表**（不只是当前可见/勾选行）的标记。
 *
 *  两个刻意的细节：
 *   1. 范围是 `props.HttpTaskListTableData` 全量（不是 displayData）：用户在"仅显示高权限"筛选下
 *      说"取消全部标记"，期望的是整表都没标记，而不是只清掉眼前这几条；
 *   2. 清完把「筛选」复位成**显示全部包**：否则筛选还停在"仅显示高权限"，表格会瞬间变空，
 *      用户会以为数据被删了。 */
function clearAllMarks(): void {
  closeAllMenus()
  const rows: any[] = props.HttpTaskListTableData || []
  let n = 0
  rows.forEach((r: any) => {
    if (r.AuthzMark) {
      r.AuthzMark = ''
      n++
    }
  })
  setMarkFilter('all')
  if (n === 0) {
    $alert.info(t('common.tip'), t('common.authzMarkClearAllNone'), 2500)
    return
  }
  $alert.info(t('common.tip'), t('common.authzMarkClearAllDone', { n }), 2500)
}

/** 右键「筛选」执行体：切换标记筛选并回到列表顶部（列表内容变了，保留旧滚动位置会看到空白） */
function setMarkFilter(which: 'all' | 'unmarked' | 'high' | 'low'): void {
  closeAllMenus()
  markFilter.value = which
  scrollTop.value = 0
  if (tableContainerRef.value) tableContainerRef.value.scrollTop = 0
}

// ================================================================
// 虚拟滚动
// ================================================================
const scrollTop = ref<number>(0)
const tableContainerRef = ref<any>(null)

const virtualInfo = computed(() => {
  const total = displayData.value?.length
  const startIdx = Math.max(0, Math.floor(scrollTop.value / ITEM_HEIGHT) - BUFFER)
  const visibleCnt = Math.ceil(tableHeight.value / ITEM_HEIGHT) + BUFFER * 2
  const endIdx = Math.min(total, startIdx + visibleCnt)

  return {
    startIdx,
    endIdx,
    totalHeight: total * ITEM_HEIGHT,
    offsetTop: startIdx * ITEM_HEIGHT,
  }
})

const virtualRows = computed(() =>
    displayData.value.slice(
        virtualInfo.value.startIdx,
        virtualInfo.value.endIdx
    )
)

function onTableScroll(e: any): void {
  scrollTop.value = e.target.scrollTop
}

// ================================================================
// 行交互
// ================================================================
const hoverRow = ref<any>(null)
const currentRow = ref<any>(null)
const urlInput = ref<string>('')

function onExportSubMenuEnter(event: MouseEvent): void {
  clearTimeout(exportSubMenuTimer)
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  exportSubMenuPos.top = rect.top
  exportSubMenuPos.left = rect.right + 2
  exportSubMenuVisible.value = true
}

function onExportSubMenuLeave(): void {
  exportSubMenuTimer = setTimeout(() => {
    if (!exportSubMenuKeepOpen.value) exportSubMenuVisible.value = false
  }, 80)
}

function hideExportSubMenu(): void {
  exportSubMenuKeepOpen.value = false
  exportSubMenuVisible.value = false
  clearTimeout(exportSubMenuTimer)
}

function handleEnterSearch(): void {
  props.filterSettings.searchText = urlInput.value
}

function statusCodeClass(code: number): string {
  if (!code) return ''
  if (code >= 200 && code < 300) return 'status-2xx'
  if (code >= 300 && code < 400) return 'status-3xx'
  if (code >= 400 && code < 500) return 'status-4xx'
  if (code >= 500) return 'status-5xx'
  return ''
}

/** 表头全选的视觉状态（2026-11-07）：由数据驱动，空列表不得显示"全选"（every 空数组恒 true） */
const isAllSelected = computed(() =>
    displayData.value.length > 0 && displayData.value.every((item: any) => item.Selected),
)
const isIndeterminate = computed(() => {
    const n = displayData.value.filter((item: any) => item.Selected).length
    return n > 0 && n < displayData.value.length
})

/** 表头全选/全不选（幂等语义：目标态由 isAllSelected 决定，与 ：checked 视觉一致） */
function TaskListTabSelectAll(): void {
    const target = !isAllSelected.value
    displayData.value.forEach((item: any) => {
        item.Selected = target
    })
}

// ================================================================
// 行高亮多选 + 复制（2026-12-27）
// 与行首勾选框（Selected = 进扫描目标）互不影响：这里只是一套独立的「高亮选中」，
// 用于 Shift 连选 / Ctrl 点选 / Ctrl+A 全选 / Ctrl+C 复制到剪贴板（TSV，可直接粘进 xlsx）。
// 键盘操作只在表格容器持有焦点时生效（点过表格任意行即可），不会抢输入框/报文编辑器里的 Ctrl+A、Ctrl+C。
// ================================================================
const rowSelIdes = ref<Set<any>>(new Set())
const rowSelAnchorIde = ref<any>(null)   // 连选锚点（Shift 点选 / Shift+方向键的起点）
const rowSelFocusIde = ref<any>(null)    // 连选当前焦点行（Shift+方向键移动它）

function isRowHighlighted(IdeTraffic: any): boolean {
  if (rowSelIdes.value.has(IdeTraffic)) return true
  // 只有一行高亮时跟随当前行（详情框展示的那条）
  return rowSelIdes.value.size === 0 && !!currentRow.value && currentRow.value.IdeTraffic === IdeTraffic
}

function rowIndexOf(IdeTraffic: any): number {
  return displayData.value.findIndex((item: any) => item.IdeTraffic === IdeTraffic)
}

function setRowRange(anchorIde: any, focusIde: any): void {
  const a = rowIndexOf(anchorIde)
  const f = rowIndexOf(focusIde)
  if (a < 0 || f < 0) return
  const [lo, hi] = a <= f ? [a, f] : [f, a]
  rowSelIdes.value = new Set(displayData.value.slice(lo, hi + 1).map((item: any) => item.IdeTraffic))
}

function onRowClick(event: MouseEvent, IdeTraffic: any): void {
  if (event.shiftKey && rowSelAnchorIde.value != null && rowIndexOf(rowSelAnchorIde.value) >= 0) {
    // Shift：锚点到当前行连选；详情框仍切到点击的这一行
    setRowRange(rowSelAnchorIde.value, IdeTraffic)
    rowSelFocusIde.value = IdeTraffic
  } else if (event.ctrlKey || event.metaKey) {
    // Ctrl：在现有高亮基础上追加/取消这一行
    if (rowSelIdes.value.size === 0 && currentRow.value) {
      rowSelIdes.value = new Set([currentRow.value.IdeTraffic])
    }
    const next = new Set(rowSelIdes.value)
    if (next.has(IdeTraffic)) next.delete(IdeTraffic)
    else next.add(IdeTraffic)
    rowSelIdes.value = next
    rowSelAnchorIde.value = IdeTraffic
    rowSelFocusIde.value = IdeTraffic
  } else {
    // 普通点击：单选，重置锚点
    rowSelIdes.value = new Set()
    rowSelAnchorIde.value = IdeTraffic
    rowSelFocusIde.value = IdeTraffic
  }
  GetHttpPackSelectRow(IdeTraffic)
}

function selectAllRows(): void {
  rowSelIdes.value = new Set(displayData.value.map((item: any) => item.IdeTraffic))
  rowSelAnchorIde.value = displayData.value[0]?.IdeTraffic ?? null
  rowSelFocusIde.value = rowSelAnchorIde.value
}

function moveRowSelFocus(step: number): void {
  if (rowSelAnchorIde.value == null || rowIndexOf(rowSelAnchorIde.value) < 0) {
    rowSelAnchorIde.value = currentRow.value?.IdeTraffic ?? displayData.value[0]?.IdeTraffic ?? null
    rowSelFocusIde.value = rowSelAnchorIde.value
    if (rowSelAnchorIde.value == null) return
  } else {
    const nextIdx = Math.max(0, Math.min(displayData.value.length - 1, rowIndexOf(rowSelFocusIde.value) + step))
    rowSelFocusIde.value = displayData.value[nextIdx].IdeTraffic
  }
  setRowRange(rowSelAnchorIde.value, rowSelFocusIde.value)
  GetHttpPackSelectRow(rowSelFocusIde.value)
}

/** 与单元格展示同口径的单元格文本（标记列取胶囊文案，其余取原始字段） */
function rowCellText(row: any, column: any): string {
  if (column.key === 'AuthzMark') {
    const parts: string[] = []
    if (row.AuthzMark) parts.push(authzMarkText(row.AuthzMark))
    if (row.RootDomainMark) parts.push(rootDomainMarkText())
    return parts.join(' ')
  }
  const v = row[column.key]
  return v == null ? '' : String(v)
}

/** 复制高亮行：表头 + 每行按可见列，制表符分隔、换行分行（Excel/WPS 粘贴自动分列） */
async function copyHighlightedRows(): Promise<void> {
  contextMenuVisible.value = false

  const ides = rowSelIdes.value
  const rows = ides.size > 0
      ? displayData.value.filter((r: any) => ides.has(r.IdeTraffic))
      : (currentRow.value ? [currentRow.value] : [])
  if (!rows.length) return

  const cols = visibleColumns.value
  const cell = (v: string) => String(v ?? '').replace(/[\t\r\n]+/g, ' ').trim()
  const lines = [cols.map((c: any) => colLabel(c)).join('\t')]
  for (const r of rows) lines.push(cols.map((c: any) => cell(rowCellText(r, c))).join('\t'))

  try {
    await navigator.clipboard.writeText(lines.join('\r\n'))
    Log(t('common.copiedRows', { n: rows.length }), '', 0)
  } catch (e: any) {
    $alert.warning(t('common.tip'), e?.message || String(e))
  }
}

function tableHasFocus(): boolean {
  const el = tableContainerRef.value
  return !!el && document.activeElement === el
}

function onTableKeydown(e: KeyboardEvent): void {
  if (!tableHasFocus()) return

  const plainMod = (e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey
  if (plainMod && e.key.toLowerCase() === 'a') {
    if (!displayData.value.length) return
    e.preventDefault()
    e.stopPropagation()
    selectAllRows()
    return
  }
  if (plainMod && e.key.toLowerCase() === 'c') {
    e.preventDefault()
    e.stopPropagation()
    copyHighlightedRows()
    return
  }
  if (e.shiftKey && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
    e.preventDefault()
    moveRowSelFocus(e.key === 'ArrowDown' ? 1 : -1)
  }
}

function GetHttpPackSelectRow(IdeTraffic: any): void {
  const row = displayData.value.find((item: any) => item.IdeTraffic === IdeTraffic)
  if (!row) return

  currentRow.value = row
  requestMode.value = row.IsRequestModified ? 'modified' : 'original'
  responseMode.value = row.IsResponseModified ? 'modified' : 'original'
  // 每条报文各自的请求/响应编码（用户手动纠偏过的会随行保存）
  syncCharsetOverrideFromRow()

  // 2026-11-28（用户口径）：切行**先清空**两侧报文框再异步装载。
  // 完整包的 Worker 解码/大文本分块插入有延迟，不清空的话上一行内容会在解码期间一直挂在框里，
  // 快速连点两行时就会看到"点第 5 行还显示第 3 行"；配合 req/resLoadSeq 序号丢弃晚完成的旧装载。
  // 2026-12-15：清空前先作废两侧序号 + 已解码缓存——上一行仍在飞的解码立即失效（不会再把
  // 旧内容写回刚清空的编辑器），旧缓存也不可能被切页签的回放路径命中。
  ++reqLoadSeq
  ++resLoadSeq
  decodedReqCache = null
  decodedResCache = null
  editor1?.clear()
  editor2?.clear()
  requestText.value = ''
  responseText.value = ''

  updateRequestEditor()
  updateResponseEditor()

  emit('rowSelected', row)
}

// ================================================================
// 进度条
// ================================================================
const progressValue = ref<number>(45)

const progressColorClass = computed(() => {
  if (progressValue.value < 30) return 'progress-low'
  if (progressValue.value < 60) return 'progress-medium'
  return 'progress-high'
})
// ================================================================
// 表格高度 / 编辑器高度 / 拖拽分割
// ================================================================
const tableHeight = ref<number>(200)
const inputAreaHeight = ref<number>(200)
const isDragging = ref<boolean>(false)
const initialY = ref<number>(0)
const editorHeight = ref<number>(400)

function startDrag(event: MouseEvent): void {
  draggingType.value = 'vertical'
  isDragging.value = true
  initialY.value = event.clientY
  document.addEventListener('mousemove', onDrag)
  document.addEventListener('mouseup', stopDrag)
  document.body.style.userSelect = 'none'
  document.body.style.cursor = 'ns-resize'
}

function resetGlobalCursor(): void {
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
}

function onDrag(event: MouseEvent): void {
  if (!isDragging.value) return
  const deltaY = event.clientY - initialY.value
  tableHeight.value = Math.max(100, tableHeight.value + deltaY)
  inputAreaHeight.value = Math.max(100, inputAreaHeight.value - deltaY)
  editorHeight.value = Math.max(100, inputAreaHeight.value - 45)
  initialY.value = event.clientY
}

function stopDrag(): void {
  isDragging.value = false
  draggingType.value = null
  document.body.style.cursor = ''
  document.removeEventListener('mousemove', onDrag)
  document.removeEventListener('mouseup', stopDrag)
  document.body.style.userSelect = ''
  document.body.style.cursor = ''
}

// ================================================================
// 编辑器
// ================================================================
const editorElement1 = ref<any>(null)
const editorElement2 = ref<any>(null)
const hexEditor1Ref = ref<any>(null)
const hexEditor2Ref = ref<any>(null)

let editor1: any, editor2: any

const activeTab = ref<string>('request')
const isSplitView = ref<boolean>(false)
// 请求/响应各自的装载状态（2026-10-21）：Worker 解码/分块插入期间在对应报文框上方显示细进度条。
// 两侧分开计数，避免一侧加载时另一侧也闪「正在加载中」。
const { loading: reqLoading, begin: beginReqLoad } = usePacketSideLoading()
const { loading: resLoading, begin: beginResLoad } = usePacketSideLoading()

// 装载序号（2026-11-28 竞态修复）：快速切行/切页签时，较早发起的 Worker 解码可能**晚于**新的
// 装载完成；序号不一致的旧装载一律丢弃（编码徽章/编辑器都不能再写），保证框里永远是最新一次选中。
let reqLoadSeq = 0
let resLoadSeq = 0

// 已解码文本缓存（2026-12-15）：切行时两侧各解码一次；此后切「请求内容/响应内容」页签
// **不再重复走 Worker 解码**，直接同步回放缓存文本 + refresh。用户口径：点页签必须立即显示。
// 根因链：①切页签此前会完整重解码一次（弱机上要数秒，期间编辑器停留在上一包/空白）；
// ②CodeMirror 在 display:none 的 pane 里 setValue 后不会自动重绘，切回来不 refresh 就
// 呈现"必须再点一下才刷新"的假死画面。缓存 + refresh 两条一起断掉。
let decodedReqCache: { key: string; text: string } | null = null
let decodedResCache: { key: string; text: string } | null = null

/** 缓存键：行 IdeTraffic + 侧 + 原始/修改 + 编码（本包显式/全局页码编码）+ 视图模式。
 *  任一影响解码结果的输入变化（切行/切换 modified/original/编码胶囊/页面编码）都会让旧缓存失配。 */
function packetCacheKey(row: any, side: 'request' | 'response'): string {
  const mode = side === 'request' ? requestMode.value : responseMode.value
  const charset = side === 'request' ? requestCharsetOverride.value : responseCharsetOverride.value
  const view = side === 'request' ? requestViewMode.value : responseViewMode.value
  return `${row?.IdeTraffic || ''}|${side}|${mode}|${charset}|${pageEncoding.value}|${view}`
}
const leftPaneFlex = ref<string>('1 1 50%')
const rightPaneFlex = ref<string>('1 1 50%')

// 每侧独立的视图模式：'normal' | 'hex' | 'render'
const requestViewMode = ref<'normal' | 'hex' | 'render'>('normal')
const responseViewMode = ref<'normal' | 'hex' | 'render'>('normal')

const requestMode = ref<'original' | 'modified'>('original')
const responseMode = ref<'original' | 'modified'>('original')
const requestText = ref<string>('')
const responseText = ref<string>('')

// ----------------------------------------------------------------
// 每侧编码（2026-11-25 新增；2026-11-28 起编码胶囊迁移到底部状态栏 .http-pkt-statusbar）
// ----------------------------------------------------------------
// 用户报障：扫描URL 里 `.xlsx` 下载整屏乱码，去「设置>页面编码」改成 UTF-8/GB2312 也没用。
// 根因两条：①二进制判定（octet-stream/zip 一律判二进制）把内容锁成 latin1 直显，二进制分支
// 从不吃编码；②全局页面编码是唯一开关，改它波及所有报文。
// 现在每条报文的**请求/响应各有一个编码胶囊**，显式选择优先级高于全局设置，见
// packetCharset.resolveExplicitCharset；选择随行数据保存（RequestCharset/ResponseCharset），
// 并在「发送到重放/爆破」时一并带过去，避免下游重新自动判定又乱码。
const requestCharsetOverride = ref<string>('Auto')
const responseCharsetOverride = ref<string>('Auto')
// 自动链实际使用的编码（Worker 解出来的 charset，'AUTO' 表示自动探测/二进制）
const requestCharsetUsed = ref<string>('')
const responseCharsetUsed = ref<string>('')

/** 胶囊显示值：自动链结果（二进制显示 BINARY；显式选择时由 badge 内部优先显示 value） */
const requestCharsetShown = computed<string>(() => requestCharsetUsed.value || '')
const responseCharsetShown = computed<string>(() => responseCharsetUsed.value || '')

/** 把行上的显式编码读进本地状态（切行/切报文时调用） */
function syncCharsetOverrideFromRow(): void {
  const row: any = currentRow.value
  requestCharsetOverride.value = String(row?.RequestCharset || 'Auto') || 'Auto'
  responseCharsetOverride.value = String(row?.ResponseCharset || 'Auto') || 'Auto'
}

/** 胶囊选择：写回行对象（供发送链路带上）+ 立即重解这一侧 */
async function onCharsetPick(side: 'request' | 'response', charset: string): Promise<void> {
  const row: any = currentRow.value
  const val: string = charset || 'Auto'
  if (side === 'request') {
    requestCharsetOverride.value = val
    if (row) row.RequestCharset = val
    await updateRequestEditor()
  } else {
    responseCharsetOverride.value = val
    if (row) row.ResponseCharset = val
    await updateResponseEditor()
  }
}

// 渲染用 HTML（computed，文本变化时自动更新）
//
// ★ 2026-10-16 修复（用户报障：UTF-8 站点渲染出来整页乱码）：
//   渲染构建器收的必须是**已解码文本**（`buildRenderHtmlFromText`），字符集走共享编码链
//   `decodePacketTextSync`（utils/packetCharset.ts）—— 优先级与本页签编辑器完全一致：
//   用户显式设置(设置>页面编码) > 本包协议头 charset > 本包 HTML meta > 行上 detectedCharset > UTF-8。
//   此前直接把 base64 交给 `buildRenderHtml`（内部 atob）⇒ 字节被逐字节摊成 latin1 字符，
//   中文（UTF-8 三字节）与 GBK 站点一律乱码。**别再改回"传 base64"**（护栏见 tests/renderCharset.test.ts）。
//   `detectedCharset` 是编辑器链路写进行上的探测结果（响应式），故 computed 仍会自动重算。
// ★ 2026-12-06 修复（用户报障：响应是图片（Content-Type: image/png）时点「渲染」满屏 base64）：
//   这两个 computed 过去只在 viewMode === 'normal' 时解码，而渲染 iframe **只在 'render' 模式挂载**——
//   真正显示的时候恰恰没解码：base64 原文直传构建器，找不到头体空行就原样输出 ⇒ 整屏 base64
//   （任何类型都中招，图片最显眼）。现在只在 render 模式构建，且一律先走 decodePacketTextSync。
//   图片正文字节另从**当前显示的这一份**报文字节里切（packetBodyBase64）：已解码文本可能已被按字符集
//   解过（显式编码 / 域名编码表会让二进制判定失效，图片字节变成替换符后就还原不回来），不能再从文本猜。
const requestRenderHtml = computed(() => {
    if (requestViewMode.value !== 'render' || !requestText.value) return ''
    return buildRenderHtmlFromText(
        decodePacketTextSync(requestText.value, {
            charsetHint: requestCharsetUsed.value || currentRow.value?.detectedCharset,
            host: currentRow.value?.Domain,
            side: 'request',
            // 本包本侧显式编码（胶囊上选的）同样作用于「渲染」预览，避免预览与编辑器不一致
            charset: requestCharsetOverride.value,
        }),
        0,
        currentRow,
        { bodyBase64: () => packetBodyBase64(requestText.value), lossyHint: t('common.renderImageLossy') },
    )
})
const responseRenderHtml = computed(() => {
    if (responseViewMode.value !== 'render' || !responseText.value) return ''
    return buildRenderHtmlFromText(
        decodePacketTextSync(responseText.value, {
            charsetHint: responseCharsetUsed.value || currentRow.value?.detectedCharset,
            host: currentRow.value?.Domain,
            side: 'response',
            charset: responseCharsetOverride.value,
        }),
        1,
        currentRow,
        { bodyBase64: () => packetBodyBase64(responseText.value), lossyHint: t('common.renderImageLossy') },
    )
})

// 新增：把 base64 转成 Uint8Array 给 HexEditor 用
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

// ----------------------------------------------------------------
// 渲染视图查找（2026-12-27，用户报障：渲染视图里按 Ctrl+F 查不了）
//
// 渲染 iframe 内的键盘/右键事件**不会冒泡到父文档** ⇒ CodeMirror 的 Ctrl-F 绑定收不到，
// 报文框右键菜单也弹不出来。这里在 iframe 文档上挂同样的入口（onRenderFrameLoad）：
//   · Ctrl+F / 右键「查找」→ 拉起渲染查找条，用 window.find 在 iframe 文档内查找（Chromium/Electron 支持）；
//   · 右键 → 弹出与报文框同一张菜单（target 仍记为该侧编辑器，各项照常可用）。
// iframe 是 srcdoc + allow-same-origin ⇒ 与父页面同源，可直接访问；若页面脚本把自己导航成
// 跨域，contentDocument 访问会抛错 ⇒ 静默跳过（只是没有查找/菜单，不影响渲染）。
// ----------------------------------------------------------------
type RenderSide = 'request' | 'response'
const renderFrameReq = ref<HTMLIFrameElement | null>(null)
const renderFrameRes = ref<HTMLIFrameElement | null>(null)
const renderFindInput = ref<HTMLInputElement | null>(null)
// side 同时只能有一侧显示查找条；hit = 上次查找是否有匹配（无匹配时输入框标红）
const renderFind = reactive<{ side: '' | RenderSide, query: string, hit: boolean }>({ side: '', query: '', hit: true })

function renderFrameOf(side: RenderSide): HTMLIFrameElement | null {
  return side === 'request' ? renderFrameReq.value : renderFrameRes.value
}

function renderFrameWin(side: RenderSide): Window | null {
  try {
    return renderFrameOf(side)?.contentWindow || null
  } catch {
    return null
  }
}

function openRenderFind(side: RenderSide): void {
  renderFind.side = side
  nextTick(() => {
    renderFindInput.value?.focus()
    renderFindInput.value?.select()
    // 换包后 iframe 重建：沿用上次关键词再查一次，避免"无匹配"的残留状态
    if (renderFind.query) runRenderFind(false)
  })
}

function runRenderFind(reverse: boolean): void {
  const w = renderFrameWin(renderFind.side as RenderSide)
  const q = renderFind.query
  if (!w || !q) { renderFind.hit = false; return }
  try {
    // window.find(aString, aCaseSensitive, aBackwards, aWrapAround, aWholeWord, aSearchInFrames, aShowDialog)
    const fn = (w as any).find
    if (typeof fn !== 'function') { renderFind.hit = false; return }
    renderFind.hit = !!fn.call(w, q, false, !!reverse, true, false, false, false)
    // 不要 w.focus()：会把焦点从查找框抢走，连按 Enter 查下一个就失效；匹配高亮由 find 自己落在 iframe 文档里
  } catch {
    renderFind.hit = false
  }
}

function closeRenderFind(): void {
  try { renderFrameWin(renderFind.side as RenderSide)?.getSelection()?.removeAllRanges() } catch { /* 跨域/已卸载 */ }
  renderFind.side = ''
  renderFind.hit = true
}

function onRenderFrameLoad(ev: Event, side: RenderSide): void {
  const el = ev.target as HTMLIFrameElement | null
  let doc: Document | null = null
  try { doc = el?.contentDocument || null } catch { return }
  if (!doc) return
  const flagged = doc as Document & { __tssFindHooked?: boolean }
  if (flagged.__tssFindHooked) return
  flagged.__tssFindHooked = true
  // 捕获阶段：抢在页面脚本自己的按键处理之前接走 Ctrl+F
  doc.addEventListener('keydown', (e: KeyboardEvent) => {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && (e.key === 'f' || e.key === 'F')) {
      e.preventDefault()
      e.stopPropagation()
      openRenderFind(side)
    }
  }, true)
  // iframe 里的点击到不了父文档的 handleClickOutside ⇒ 菜单要在这里关
  // （mousedown 先于 contextmenu 触发：右键时先关旧的、再在 contextmenu 里开新的，互不影响）
  doc.addEventListener('mousedown', () => { ctxMenu.show = false })
  doc.addEventListener('contextmenu', (e: MouseEvent) => {
    e.preventDefault()
    const rect = el?.getBoundingClientRect()
    if (!rect) return
    ctxMenu.show = true
    ctxMenu.x = Math.round(rect.left + e.clientX)
    ctxMenu.y = Math.round(rect.top + e.clientY)
    ctxMenu.target = side === 'request' ? 'editor1' : 'editor2'
  })
}

// ----------------------------------------------------------------
// 视图模式切换
// ----------------------------------------------------------------
function setViewMode(side: 'request' | 'response', mode: 'normal' | 'hex' | 'render'): void {
  if (side === 'request') {
    const prev = requestViewMode.value
    requestViewMode.value = mode
    // 离开渲染视图：查找条随 iframe 一起收起
    if (mode !== 'render' && renderFind.side === 'request') closeRenderFind()
    if (mode === 'normal') {
      nextTick(async () => {
        editor1?.updateHeight()
        // 复用统一的装载函数：解码 + 进度条状态一处维护（2026-10-21）
        await updateRequestEditor()
      })
    }
  } else {
    const prev = responseViewMode.value
    responseViewMode.value = mode
    if (mode !== 'render' && renderFind.side === 'response') closeRenderFind()
    if (mode === 'normal') {
      nextTick(async () => {
        editor2?.updateHeight()
        await updateResponseEditor()
      })
    }
  }
}

function toggleRequestHex(): void {
  setViewMode('request', requestViewMode.value === 'hex' ? 'normal' : 'hex')
}

function toggleResponseHex(): void {
  setViewMode('response', responseViewMode.value === 'hex' ? 'normal' : 'hex')
}

function toggleRequestRender(): void {
  setViewMode('request', requestViewMode.value === 'render' ? 'normal' : 'render')
}

function toggleResponseRender(): void {
  setViewMode('response', responseViewMode.value === 'render' ? 'normal' : 'render')
}

// ----------------------------------------------------------------
// 编辑器文本更新
// ----------------------------------------------------------------
function setActiveTab(tab: 'request' | 'response'): void {
  activeTab.value = tab
  if (!currentRow.value) return
  nextTick(() => {
    // 2026-12-15：切页签优先走**已解码缓存**的同步回放，不再重复走 Worker 解码。
    // 旧行为是切页签完整重解码一次：弱机上要数秒，期间编辑器停留在上一包内容/空白，
    // 表现为"点了响应 tab 还显示上一个数据包、过一会才变"；有时解码排队/失败则一直不刷新。
    // 同时，CodeMirror 在 display:none 的 pane 里被 setValue 后切回来不会自动重绘
    // （用户口径"必须再点一下才刷新"），所以回放后强制 updateHeight()（内部 refresh + setSize）。
    if (tab === 'request') {
      const hit = decodedReqCache && decodedReqCache.key === packetCacheKey(currentRow.value, 'request')
      if (hit) {
        editor1?.setValue(decodedReqCache.text)
        editor1?.updateHeight()
        return
      }
      updateRequestEditor()
    } else {
      const hit = decodedResCache && decodedResCache.key === packetCacheKey(currentRow.value, 'response')
      if (hit) {
        editor2?.setValue(decodedResCache.text)
        editor2?.updateHeight()
        return
      }
      updateResponseEditor()
    }
  })
}

// 2026-09-10：页面编码变更（设置>基础设置，立即生效）→ 重新解码当前选中数据包
// 2026-11-25：本包本侧已显式选择编码的一侧**不跟随全局**（用户的单包纠偏优先）；
// 只有该侧是 Auto（跟随自动链）时才重解。
watch(pageEncoding, async () => {
  const reqFollows = !isExplicitCharset(requestCharsetOverride.value)
  const resFollows = !isExplicitCharset(responseCharsetOverride.value)
  if (reqFollows) await updateRequestEditor()
  if (resFollows) await updateResponseEditor()
})

async function updateRequestEditor(): Promise<void> {
  const row: any = currentRow.value
  if (!row) return
  // 行快照 + 装载序号（2026-11-28）：后续 await 期间 currentRow 可能已被切到别的行，
  // 一律用快照 row 取数，序号不一致的旧装载在关键写回点直接丢弃。
  const seq = ++reqLoadSeq
  const b64 = requestMode.value === 'modified'
      ? (row.RawRequestModified || row.RawRequestOriginal || '')
      : (row.RawRequestOriginal || '')

  requestText.value = b64

  if (requestViewMode.value === 'normal') {
    const done = beginReqLoad()
    try {
      // 本包本侧显式编码优先级最高（覆盖二进制判定），见 packetCharset.resolveExplicitCharset
      const local = requestCharsetOverride.value
      const reqEnc2 = await resolvePacketCharset(row?.Domain || '', base64ToUtf8(row.RequestHeadersRaw), b64, undefined, 'request', local)
      // 解码期间用户已切到别的行/发起更新的装载 → 丢弃本次结果（编辑器/编码徽章都不能再写）
      if (seq !== reqLoadSeq) return
      requestCharsetUsed.value = reqEnc2 && reqEnc2 !== 'Auto' ? reqEnc2.toUpperCase() : ''
      // 兼容旧字段：其它组件仍读 detectedCharset（显示用）——写回**本行**（快照），不再污染新选中行
      row.detectedCharset = requestCharsetUsed.value
      await applyDecodedToEditor(editor1, b64, reqEnc2, row?.Domain, 'request', local, () => seq !== reqLoadSeq, row)
    } finally {
      done()
    }
  }
}

async function updateResponseEditor(): Promise<void> {
  const row: any = currentRow.value
  if (!row) return
  const seq = ++resLoadSeq
  const b64 = responseMode.value === 'modified'
      ? (row.RawResponseModified || row.RawResponseOriginal || '')
      : (row.RawResponseOriginal || '')

  responseText.value = b64

  if (responseViewMode.value === 'normal') {
    const done = beginResLoad()
    try {
      const local = responseCharsetOverride.value
      const respEnc2 = await resolvePacketCharset(row?.Domain || '', row.ResponseHeadersRaw, b64, undefined, 'response', local)
      if (seq !== resLoadSeq) return
      responseCharsetUsed.value = respEnc2 && respEnc2 !== 'Auto' ? respEnc2.toUpperCase() : ''
      row.detectedCharset = responseCharsetUsed.value
      await applyDecodedToEditor(editor2, b64, respEnc2, row?.Domain, 'response', local, () => seq !== resLoadSeq, row)
    } finally {
      done()
    }
  }
}

function onHex1Change(newBytes: Uint8Array | string): void {
  if (newBytes instanceof Uint8Array) {
    let binary = ''
    for (let i = 0; i < newBytes.length; i++) binary += String.fromCharCode(newBytes[i])
    requestText.value = btoa(binary)
  } else {
    requestText.value = newBytes
  }
}

function onHex2Change(newBytes: Uint8Array | string): void {
  if (newBytes instanceof Uint8Array) {
    let binary = ''
    for (let i = 0; i < newBytes.length; i++) binary += String.fromCharCode(newBytes[i])
    responseText.value = btoa(binary)
  } else {
    responseText.value = newBytes
  }
}

function toggleSplitView(): void {
  isSplitView.value = !isSplitView.value
  nextTick(() => {
    editor1?.updateHeight()
    editor2?.updateHeight()
    if (isSplitView.value) {
      // requestText/responseText 是 **base64 原始口径**（RawRequestOriginal 等），
      // 直接 setValue 会把 base64 当报文显示（2026-10-21 用户反馈的同类问题）。
      // 分屏两侧必须和切页签一样走解码链。
      void updateRequestEditor()
      void updateResponseEditor()
    }
  })
}

// 监听数据变化（新流量进来）
watch(
    () => props.HttpTaskListTableData?.length,
    () => applyFilter(),
)

// ----------------------------------------------------------------
// 域名编码学习（2026-11-11）
// ----------------------------------------------------------------
// 用户口径：一个域名只要**任一**请求/响应声明过 charset（协议头或 HTML meta），就记进全局域名表；
// 同域名下没有声明报文的请求/响应/渲染都用它兜底（Auto 模式）。表是会话级内存（不落盘），
// 所以编辑已保存任务时（重启后重新拉取扫描URL）这里自动把历史数据包遍历一遍重建。
//
// 性能：按游标只扫新增行；每 20 行让出一次事件循环，避免几千行时卡住界面。
const learnedCharsetRows = new WeakSet<object>()
let charsetLearnIndex = 0
let charsetLearning = false

async function learnDomainCharsetsFromRows(): Promise<void> {
  if (charsetLearning) return
  charsetLearning = true
  try {
    const rows: any[] = props.HttpTaskListTableData || []
    if (rows.length < charsetLearnIndex) charsetLearnIndex = 0 // 列表被清空/替换
    let n = 0
    for (let i = charsetLearnIndex; i < rows.length; i++) {
      const row = rows[i]
      if (!row || typeof row !== 'object') continue
      if (learnedCharsetRows.has(row)) continue
      learnedCharsetRows.add(row)
      const host = row.Domain || row.URL
      if (host) {
        // 请求头字段是 base64；learnCharsetFromPacket 内部会判别 base64/明文。
        learnCharsetFromPacket({
          host,
          headerText: row.RequestHeadersRaw,
          raw: row.RawRequestOriginal,
          headerPriority: 1,
        })
        // 响应头是明文；没有头声明时继续看 RawResponseOriginal 的 HTML meta。
        learnCharsetFromPacket({
          host,
          headerText: row.ResponseHeadersRaw,
          raw: row.RawResponseOriginal,
          headerPriority: 3,
        })
      }
      if (++n % 20 === 0) await new Promise<void>((resolve) => setTimeout(resolve, 0))
    }
    charsetLearnIndex = rows.length
  } finally {
    charsetLearning = false
  }
}

watch(
    () => props.HttpTaskListTableData?.length,
    () => { void learnDomainCharsetsFromRows() },
    { immediate: true },
)

// 监听过滤规则变化（包括初始化赋值）
watch(
    () => JSON.stringify(props.filterSettings),
    () => applyFilter(),
    { immediate: true }  // ← 关键：组件挂载时立即执行一次
)

// 监听 webTaskConf 黑白名单变化
watch(
    () => JSON.stringify(props.webTaskConf?.DefDomainListBlackWhite),
    () => applyFilter(),
)
watch(isSplitView, (val: boolean) => {
  if (val) {
    nextTick(() => {
      hexEditor1Ref.value?.setValue(requestText.value)
      hexEditor2Ref.value?.setValue(responseText.value)
    })
  }
})

// 水平拖拽分割条
function startHorizontalDrag(event: MouseEvent): void {
  const container = (event.target as HTMLElement).parentElement as HTMLElement
  const totalW = container.getBoundingClientRect().width - 5
  let lastX = event.clientX

  function onMove(e: MouseEvent): void {
    const delta = e.clientX - lastX
    lastX = e.clientX

    const leftEl = container.querySelector('.editor-pane:first-child') as HTMLElement
    const rightEl = container.querySelector('.editor-pane:last-child') as HTMLElement

    if (!leftEl || !rightEl) return

    const newLeftW = Math.max(
        150,
        Math.min(totalW - 150, leftEl.getBoundingClientRect().width + delta)
    )

    leftEl.style.flex = `0 0 ${newLeftW}px`
    rightEl.style.flex = `0 0 ${totalW - newLeftW}px`

    editor1?.updateHeight()
    editor2?.updateHeight()
  }

  function onUp(): void {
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

// ================================================================
// 编辑器右键菜单
// ================================================================
const ctxMenu = reactive<{
  show: boolean,
  x: number,
  y: number,
  target: any
}>({
  show: false,
  x: 0,
  y: 0,
  target: null
})

const isJsonFormatVisible = computed<boolean>(() => {
  if (ctxMenu.target === 'editor1') return requestViewMode.value === 'normal'
  if (ctxMenu.target === 'editor2') return responseViewMode.value === 'normal'
  return true
})

/** 「格式化 Json」/「还原 Json」：文案与动作同源（useHttpEditor.toggleJsonFormat），每次打开菜单重算 */
const ctxJsonLabel = computed<string>(() => {
  void ctxMenu.show
  const inst: any = ctxMenu.target === 'editor1' ? editor1 : editor2
  return t(inst?.isJsonFormatted?.() ? 'common.restoreJson' : 'common.formatJson')
})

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

function setupEditorContextMenu(): void {
  function attachMenu(cm: any, target: string): void {
    if (!cm) return
    cm.getWrapperElement().addEventListener('contextmenu', (e: MouseEvent) => {
      e.preventDefault()
      e.stopPropagation()
      // 2026-12-17：已有选区保留（编码/解码/剪切/复制都作用于它）；无选区才把光标移到右键处
      preparePacketContextMenu(cm, e)
      ctxMenu.show = true
      ctxMenu.x = e.clientX
      ctxMenu.y = e.clientY
      ctxMenu.target = target
    })
  }

  attachMenu(editor1?.getEditor?.(), 'editor1')
  attachMenu(editor2?.getEditor?.(), 'editor2')
}

/**
 * 格式化 Json ↔ 还原 Json（2026-12-27 修复）：统一走 useHttpEditor.toggleJsonFormat。
 * 旧实现直接 `doc.setValue(...)`：① 整篇替换把自定义高亮标记清空后没人重新调度高亮 ⇒ 格式化后
 * JSON 着色消失；② 只格式化不还原。非 JSON 报文给出提示（旧实现只 console.error，点了像没反应）。
 */
function ctxFormatJson(): void {
  ctxMenu.show = false
  const inst = ctxMenu.target === 'editor1' ? editor1 : editor2
  if (inst?.toggleJsonFormat() === null) {
    $alert.warning(t('common.tip'), t('Replay.Alert.InvalidJson'))
  }
}

/** 右键「查找 (Ctrl+F)」：报文框 = 编辑器自带搜索面板；渲染视图 = 渲染查找条（见 openRenderFind） */
function ctxFind(): void {
  ctxMenu.show = false
  const isRequest = ctxMenu.target === 'editor1'
  const side: RenderSide = isRequest ? 'request' : 'response'
  const inRender = isRequest ? requestViewMode.value === 'render' : responseViewMode.value === 'render'
  if (inRender) { openRenderFind(side); return }
  ;(isRequest ? editor1 : editor2)?.toggleSearch(true)
}

async function ctxPasteHex(): Promise<void> {
  ctxMenu.show = false
  let clipText = ''

  try { clipText = await navigator.clipboard.readText() } catch { return }
  if (!clipText) return

  const inst = ctxMenu.target === 'editor1' ? editor1 : editor2
  const cm = inst?.getEditor?.()
  if (!cm) return

  const hexStr = Array.from(clipText)
      .map(c => c.charCodeAt(0).toString(16).padStart(2, '0').toUpperCase())
      .join(' ')

  const doc = cm.getDoc()
  doc.replaceRange(hexStr, doc.getCursor('from'), doc.getCursor('to'))
}

function ctxClose(): void {
  ctxMenu.show = false
}

/** Esc 关闭编辑器右键菜单（2026-11-01）：仅菜单打开时拦截，避免影响 CodeMirror 自身的 Esc 语义 */
function onEditorCtxEsc(e: KeyboardEvent): void {
  if (!ctxMenu.show) return
  if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); ctxMenu.show = false }
}

// ================================================================
// 右键主菜单
// ================================================================
const contextMenuVisible = ref<boolean>(false)
const menuX = ref<number>(0)
const menuY = ref<number>(0)

function showContextMenu(event: MouseEvent): void {
  contextMenuVisible.value = true
  menuX.value = event.clientX
  menuY.value = event.clientY
  // 2026-10-15：记录**右键所在行**的数据包标识（标记的兜底目标：一条都没勾选时标这一行）。
  // 行上带 `:data-ide="item.IdeTraffic"`（表格模板里），虚拟滚动的占位行没有该属性 → 取到空串。
  const tr = (event.target as HTMLElement | null)?.closest?.('tr')
  ctxRowIde.value = tr?.getAttribute('data-ide') || ''
  // 二级菜单不跨次右键残留（否则新菜单一打开就带着上一次的二级浮层）
  ctxSub.which = null
  ctxSubKeepOpen.value = false
}

function handleClickOutside(event: MouseEvent): void {
  const inside = Array.from(
      document.querySelectorAll('.context-menu, .submenu-fixed')
  ).some(el => el.contains(event.target as Node))

  if (!inside) {
    contextMenuVisible.value = false
    ctxMenu.show = false
    hideSubMenu()
  }
}

function handleColumnMenuOutside(event: MouseEvent): void {
  const menu = document.querySelector('.column-setting-menu')
  if (menu && !(menu as any).contains(event.target)) {
    showColumnMenu.value = false
  }
}

// ================================================================
// 透传二级菜单
// ================================================================
const subMenuVisible = ref<boolean>(false)
const subMenuKeepOpen = ref<boolean>(false)
const subMenuPos = reactive<{ top: number, left: number }>({ top: 0, left: 0 })
let subMenuTimer: any = null

function onSubMenuEnter(event: MouseEvent): void {
  clearTimeout(subMenuTimer)
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  subMenuPos.top = rect.top
  subMenuPos.left = rect.right + 2
  subMenuVisible.value = true
}

function onSubMenuLeave(): void {
  subMenuTimer = setTimeout(() => {
    if (!subMenuKeepOpen.value) subMenuVisible.value = false
  }, 80)
}

function hideSubMenu(): void {
  subMenuKeepOpen.value = false
  subMenuVisible.value = false
  clearTimeout(subMenuTimer)
}

// ================================================================
// 菜单操作
// ================================================================

/**
 * 当前行的完整地址（2026-12-14 统一走 fullUrlOfRow → canonicalJoin）。
 *
 * 原实现用 `joinUrl(Domain, URL, RequestHeadersRaw)`，历史脏数据（URL 列里带着 `https://域名/`
 * 前缀、或 Domain 没有协议）会拼出 `https://a.com/https://a.com/x` 这类地址——用户报障的
 * "右键重新请求拼接有 bug"。canonicalJoin 统一按抓包口径拼，两份都已规范化时就是幂等的
 * `Domain + URL`。
 */
function currentRowFullUrl(): string {
  return fullUrlOfRow(currentRow.value)
}

//菜单右键打开URL地址
async function openUrl(): Promise<void> {
  const url = currentRowFullUrl()

  contextMenuVisible.value = false
  if (!url) return

  await window.api?.openExternal(url)
}

//菜单右键复制Url地址
async function copyUrl(): Promise<void> {
  const url = currentRowFullUrl()

  contextMenuVisible.value = false
  if (!url) return

  await navigator.clipboard.writeText(url)
  Log('已复制 URL' + url, "", 0)
}

// ================================================================
// 批量导入文件（2026-12-14）
// ================================================================
//
// 用户口径：拖文件进列表 = 右键「批量导入URL」；导入的 URL 必须规范成抓包口径
// （Domain = 协议+域名+端口；URL = 不带域名/协议的路径），否则"重新请求/复制/重放"到处拼错。
// 支持四种格式并自动识别（格式层见 components/js/utils/urlImport.ts）：
//   纯 URL 文本（.txt）、CSV、JSON（显示列/完整字段导出）、XLSX（本模块右键导出。
//   xlsx 需要 deflate 解压；Content-Encoding 场景浏览器原生有 DecompressionStream，
//   Electron 打包时再走 IPC 兜底）。

const IMPORT_MAX_BYTES = 256 * 1024 * 1024 // 256MB：超过就是误拖的可执行文件/视频，直接拒
/** 拖拽离开的嵌套计数（dragenter/dragleave 会在子元素间来回触发，用计数防闪烁） */
let dragDepth = 0

/**
 * xlsx 的 deflate 解压器（同步接口）：`parseImportedFile` 同步调用它。
 * 优先主进程 node:zlib（Electron 里一定有，见 preload 的 inflateRawSync）；
 * 没有时抛错 → 提示用户环境异常（浏览器原生 DecompressionStream 是异步的，这里不用）。
 */
function makeInflateForXlsx(): (data: Uint8Array) => Uint8Array {
  return (data: Uint8Array): Uint8Array => {
    const fn = (window.api as any)?.inflateRawSync
    if (typeof fn !== 'function') throw new Error('inflateRawSync unavailable')
    const r = fn(Array.from(data))
    return r instanceof Uint8Array ? r : new Uint8Array(r)
  }
}

/** 统一的 AddUrl 下发（所有导入路径：拖拽 / 按钮 / 右键批量导入） */
async function sendAddUrl(text: string): Promise<void> {
  if (props.webTaskConf.TaskIde === '' || props.webTaskConf.TaskIde === null) {
    $alert.error('添加错误', '任务当前任务Id为空,请确认是否连接集群控制器成功后再添加或重启程序后重试!', 3000)
    return
  }
  await window.api?.TcpSend('MainGui', 'AddUrl', '', '', JSON.stringify({
    CommandA: 'AddUrl',
    Data: { TaskIde: props.webTaskConf.TaskIde, AddUrl: text },
  }))
}

/**
 * 统一导入入口（2026-12-14）：拖拽 / 按钮 / 右键「批量导入URL」共用。
 * txt / csv / json / xlsx 自动识别，导入前一律规范化成抓包口径的完整地址。
 */
async function importFileBytes(bytes: Uint8Array, fileName: string): Promise<boolean> {
  if (props.webTaskConf.TaskIde === '' || props.webTaskConf.TaskIde === null) {
    $alert.error('添加错误', '任务当前任务Id为空,请确认是否连接集群控制器成功后再添加或重启程序后重试!', 3000)
    return false
  }
  if (!bytes.length) return false
  if (bytes.length > IMPORT_MAX_BYTES) {
    $alert.warning(t('common.tip'), t('common.importFileTooLarge'))
    return false
  }

  let kind: ImportFileKind = 'text'
  let records: ImportedUrlRecord[] = []
  try {
    kind = sniffImportKind(bytes, fileName)
    records = kind === 'xlsx'
        ? parseImportedFile(bytes, fileName, makeInflateForXlsx()).records
        : parseImportedFile(bytes, fileName).records
  } catch (e: any) {
    $alert.warning(t('common.tip'), t('common.importParseFailed', { msg: e?.message || String(e) }))
    return false
  }

  if (!records.length) {
    $alert.warning(t('common.tip'), t('common.importEmpty'))
    return false
  }

  const lines = records.map((r) => r.fullUrl!).filter(Boolean)
  await sendAddUrl(lines.join('\n'))
  Log(t('common.importDone', { n: lines.length, kind }), '', 0)
  return true
}

/** 按钮「导入文件」：系统文件选择框 → 统一导入 */
async function pickImportFile(): Promise<void> {
  const filePath = await window.api?.replay?.selectFile()
  if (!filePath) return
  try {
    const result = await readFileBytes(filePath)
    await importFileBytes(new Uint8Array(result.bytes), filePath)
  } catch (e: any) {
    $alert.warning(t('VulnWasm.Alert.ReadFileFailed'), e?.message || String(e))
  }
}

/**
 * 右键「批量导入URL」（2026-12-14 升级）：原来只按纯文本读文件，现在与拖拽同一解析链
 * —— txt / csv / json / xlsx 自动识别，导入前规范成抓包口径。
 */
async function exportURL(): Promise<void> {
  contextMenuVisible.value = false
  await pickImportFile()
}

// ── 拖拽导入（2026-12-14）：拖文件进扫描URL 表格 = 批量导入URL ──
const dropActive = ref<boolean>(false)

function dragHasFiles(e: DragEvent): boolean {
  const dt = e.dataTransfer
  if (!dt) return false
  const types = Array.from(dt.types || [])
  return types.includes('Files') || (dt.files?.length ?? 0) > 0
}

function onDragEnter(e: DragEvent): void {
  if (!dragHasFiles(e)) return
  dragDepth++
  dropActive.value = true
}

function onDragOver(e: DragEvent): void {
  if (!dragHasFiles(e)) return
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'
}

function onDragLeave(e: DragEvent): void {
  if (!dragHasFiles(e)) return
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) dropActive.value = false
}

async function onDrop(e: DragEvent): Promise<void> {
  dragDepth = 0
  dropActive.value = false
  const files = Array.from(e.dataTransfer?.files || [])
  if (!files.length) return

  // 多选拖入时逐个解析、合并到同一批；Electron 32+ File 没有 .path，走 preload 的 webUtils
  const lines: string[] = []
  const seen = new Set<string>()
  let lastError = ''
  for (const f of files) {
    try {
      const path = (window.api as any)?.getPathForFile?.(f) || (f as any).path || ''
      const bytes = path
          ? new Uint8Array((await readFileBytes(path)).bytes)
          : new Uint8Array(await f.arrayBuffer())
      const name = path || f.name
      const kind = sniffImportKind(bytes, name)
      const recs = kind === 'xlsx'
          ? parseImportedFile(bytes, name, makeInflateForXlsx()).records
          : parseImportedFile(bytes, name).records
      for (const r of recs) {
        if (!r.fullUrl) continue
        const key = r.fullUrl.toLowerCase()
        if (seen.has(key)) continue
        seen.add(key)
        lines.push(r.fullUrl)
      }
    } catch (err: any) {
      lastError = err?.message || String(err)
    }
  }

  if (!lines.length) {
    $alert.warning(t('common.tip'), lastError ? t('common.importParseFailed', { msg: lastError }) : t('common.importEmpty'))
    return
  }

  await sendAddUrl(lines.join('\n'))
  Log(t('common.importDone', { n: lines.length, kind: 'file' }), '', 0)
}

// ── 行 → 抓包口径 Domain / URL（显示与导出共用，2026-12-14）──
//
// 手工导入的行（AddUrl）控制器没给报文头，Domain/URL 列是空字符串 ⇒ 显示与导出都从完整地址
// 现推，口径与 mitm 抓包一致：Domain = 协议+域名+端口，URL = 以 / 开头、不含域名与协议的路径。
// 已是抓包口径的行原样返回（幂等）。
function resolveRowUrlFields(row: any): { domain: string, path: string } {
  if (!row) return { domain: '', path: '' }
  const rawDomain = String(row.Domain ?? '').trim()
  const rawPath = String(row.URL ?? '').trim()
  const looksCanonical = /^https?:\/\//i.test(rawDomain) && rawPath.startsWith('/') && !/^https?:\/\//i.test(rawPath)
  if (looksCanonical) return { domain: rawDomain.replace(/\/+$/, ''), path: rawPath }

  const parts = formatUrlParts(fullUrlOfRow(row))
  if (parts) return { domain: parts.domain, path: parts.url }
  return { domain: rawDomain, path: rawPath }
}

/** 任意行的完整地址（不依赖 currentRow） */
function fullUrlOfRow(row: any): string {
  if (!row) return ''
  const joined = canonicalJoin(row.Domain, row.URL, row.TLS === 'HTTP' ? 'http' : 'https')
  if (joined) return joined
  // 兜底：极少数非 http(s) 行（ws/sse）仍交给旧的 joinUrl
  return joinUrl(row.Domain, row.URL, row.RequestHeadersRaw)
}

// ── 导出为 XLSX（2026-12-14）──
function batchExportXlsx(): void {
  contextMenuVisible.value = false

  const rows = displayData.value.filter((r: any) => r.Selected)
  const source = rows.length ? rows : displayData.value

  if (!source.length) {
    $alert.warning(t('common.tip'), '列表为空')
    return
  }

  // 列与抓包口径一致（Domain/URL），导入时 Domain+URL 能原样还原成完整地址 ⇒ 导出→导入闭环
  const columns: ExportColumn[] = [
    { key: 'Domain', title: 'Domain', value: (r: any) => resolveRowUrlFields(r).domain },
    { key: 'URL', title: 'URL', value: (r: any) => resolveRowUrlFields(r).path },
    { key: 'Method', title: 'Method', value: (r: any) => String(r.Method ?? '') },
    { key: 'Title', title: 'Title', value: (r: any) => String(r.Title ?? '') },
  ]

  try {
    const bytes = buildXlsx([{
      name: 'ScanURL',
      header: columns.map((c) => c.title),
      rows: source.map((r: any) => columns.map((c) => c.value(r))),
      widths: [38, 60, 10, 40],
    }])
    _downloadBlob(
        new Blob([bytes as any], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }),
        'scan_url.xlsx',
    )
  } catch (e: any) {
    console.error('[扫描URL]导出 xlsx 失败:', e)
    $alert.warning(t('common.tip'), e?.message || String(e))
  }
}

/**
 * 发送到重放/爆破的载荷（2026-11-25）：在原始行上**叠加本侧显式编码**。
 *
 * 为什么要叠加：重放/爆破是独立组件，各自会重新走一遍自动判定。用户在扫描URL 里
 * 手动把某侧编码改成 GBK/UTF-8（或二进制）后，如果只传原始行，下游会重新判成二进制/别的编码
 * ⇒ "在扫描URL 里正常、发过去又乱码"。这里把显式选择一并带过去（字段名与行字段一致）。
 */
function buildSendPayload(row: any): any {
  if (!row || typeof row !== 'object') return row
  return {
    ...row,
    RequestCharset: requestCharsetOverride.value || row.RequestCharset || 'Auto',
    ResponseCharset: responseCharsetOverride.value || row.ResponseCharset || 'Auto',
    // 自动链实际使用的编码（下游可据此跳过重新探测）
    RequestCharsetUsed: requestCharsetUsed.value || row.RequestCharsetUsed || '',
    ResponseCharsetUsed: responseCharsetUsed.value || row.ResponseCharsetUsed || '',
  }
}

function sendRowToReplay(): void {
  contextMenuVisible.value = false
  const row = currentRow.value
  if (!row) {
    $alert.warning(t('common.tip'), '请先点击一行数据包')
    return
  }
  eventBus.emit('newTask:sendToReplayHTTP', buildSendPayload(row))
  window.dispatchEvent(new CustomEvent('ai-goto-replay')) // 切到「数据包重放」页签并选中新包（2026-10-31）
}

/** 行右键「发送到爆破列表」（3.538）：行字段透传（RequestHeadersRaw/RequestBody/Method/TLS…），
 *  接收端用与重放 HttpReceivePacket 同源的 buildRawHttpRequest 拼 raw；落点由 App 仲裁 */
function sendRowToBrute(): void {
  contextMenuVisible.value = false
  const row = currentRow.value
  if (!row) {
    $alert.warning(t('common.tip'), '请先点击一行数据包')
    return
  }
  sendPacketToBrute(buildSendPayload(row))
  $alert.success(t('NewWebTask.InterceptBruteTitle'), t('NewWebTask.InterceptBruteSent'), 2500)
}

/** 编辑器右键「发送到爆破列表」（3.538）：与 sendCurrentRowToReplay 同口径（发送当前行数据） */
function sendCurrentRowToBrute(): void {
  ctxClose()
  const row = currentRow.value
  if (!row) return
  sendPacketToBrute(buildSendPayload(row))
  $alert.success(t('NewWebTask.InterceptBruteTitle'), t('NewWebTask.InterceptBruteSent'), 2500)
}

// ── 批量导出：URL ──
function batchExportUrls(): void {
  contextMenuVisible.value = false

  const rows = displayData.value.filter((r: any) => r.Selected)
  const source = rows.length ? rows : displayData.value

  if (!source.length) {
    $alert.warning(t('common.tip'), '列表为空')
    return
  }

  // 2026-12-14：统一按抓包口径规范化（原 buildFullURL 会把「URL 列已带完整地址」的行原样返回，
  // 手工导入行（Domain/URL 为空）又会导出成空串 —— 现在一律走 fullUrlOfRow）
  const lines = [...new Set(
      source.map(fullUrlOfRow).filter(Boolean)
  )]

  _downloadText(lines.join('\n'), 'urls.txt')
}

// ── 批量导出：域名 ──
function batchExportDomains(): void {
  contextMenuVisible.value = false

  const rows = displayData.value.filter((r: any) => r.Selected)
  const source = rows.length ? rows : displayData.value

  if (!source.length) {
    $alert.warning(t('common.tip'), '列表为空')
    return
  }

  const domains = [...new Set(
      source.map((r: any) => resolveRowUrlFields(r).domain).filter(Boolean)
  )]

  _downloadText(domains.join('\n'), 'domains.txt')
}

// ── 批量导出：选中行原始完整 JSON ──
function batchExportRawJson(): void {
  contextMenuVisible.value = false

  const rows = displayData.value.filter((r: any) => r.Selected)
  const source = rows.length ? rows : displayData.value

  if (!source.length) {
    $alert.warning(t('common.tip'), '列表为空')
    return
  }

  const RAW_FIELDS = [
    'RawRequestOriginal',
    'RawResponseOriginal',
    'RawRequestModified',
    'RawResponseModified'
  ]

  const data = source.map((r: any) => {
    const obj: any = { ...r }

    RAW_FIELDS.forEach((k: string) => {
      const raw = r[k]

      if (raw !== undefined && raw !== null) {
        obj[k] = toBase64Safe(raw)
      } else {
        delete obj[k]
      }
    })

    return obj
  })

  _downloadText(JSON.stringify(data, null, 2), 'raw_export.json')
}

function toBase64Safe(val: any): string {
  if (!val) return ''

  if (typeof val === 'string') return val

  if (val instanceof Uint8Array) {
    let binary = ''
    for (let i = 0; i < val.length; i++) {
      binary += String.fromCharCode(val[i])
    }
    return btoa(binary)
  }

  try {
    return btoa(String(val))
  } catch {
    return ''
  }
}

// ── 批量导出：当前显示列字段（JSON）──
function batchExportJson(): void {
  contextMenuVisible.value = false

  const rows = displayData.value.filter((r: any) => r.Selected)
  const source = rows.length ? rows : displayData.value

  if (!source.length) {
    $alert.warning(t('common.tip'), '列表为空')
    return
  }

  const visibleKeys = visibleColumns.value.map((c: any) => c.key)
  const allKeys = tableColumns.map((c: any) => c.key)

  const isAllVisible =
      visibleKeys.length === allKeys.length &&
      visibleKeys.every((k: any) => allKeys.includes(k))

  let data: any

  if (isAllVisible) {
    data = source.map((r: any) => {
      const obj: any = {}
      allKeys.forEach((k: any) => {
        obj[k] = r[k] ?? ''
      })
      return obj
    })
  } else {
    data = source.map((r: any) => {
      const obj: any = {}
      visibleKeys.forEach((k: any) => {
        obj[k] = r[k] ?? ''
      })
      return obj
    })
  }

  _downloadText(JSON.stringify(data, null, 2), 'export.json')
}

// ── 内部：触发浏览器下载文本文件 ──
function _downloadText(content: string, filename: string): void {
  _downloadBlob(new Blob([content], { type: 'text/plain;charset=utf-8' }), filename)
}

// ── 内部：触发浏览器下载任意 Blob（xlsx 也走它）──
function _downloadBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

function sendCurrentRowToReplay(): void {
  ctxClose()
  const row = currentRow.value
  if (!row) return
  eventBus.emit('newTask:sendToReplayHTTP', buildSendPayload(row))
  window.dispatchEvent(new CustomEvent('ai-goto-replay')) // 切到「数据包重放」页签并选中新包（2026-10-31）
}

//将数据转发到Gui节点
async function forwardToGuiNode(node: any): Promise<void> {
  contextMenuVisible.value = false
  hideSubMenu()

  const row = currentRow.value
  if (!row) {
    $alert.warning(t('common.tip'), '请先点击一行数据包')
    return
  }

  const rawData = JSON.parse(JSON.stringify(currentRow.value))

  const result = {
    CommandA: "forwardToGuiNode",
    TaskIde: currentRow.value?.TaskIde,
    Data: rawData,
  }

  const jsonStr = JSON.stringify(result)
  await window.api?.TcpSend("MainGui", "forwardToGuiNode", node.NodeUUID, "", jsonStr)
}

/**
 * 清空「请求内容/响应内容」两个报文明细框（2026-12-14 用户报障）。
 *
 * 用户口径："清空列表数据 / 删除选中后，下方高亮代码包框里还显示上一个选中（已被删掉）的包，
 * 此时应该显示空内容或选中下一个包"。
 *
 * 为什么原 clearData 设了 currentRow=null 框里还留着：编辑器是 CodeMirror 实例，
 * `currentRow.value = null` 只影响模板里的 v-if 标签，**不会清空实例内容**；
 * 之前内容靠"点新行 → GetHttpPackSelectRow → editor.clear()"刷新，删完没有下一行就留下旧内容。
 * 这里统一：作废在途装载序号（丢弃晚到的解码结果）→ 清空两侧实例与 requestText/responseText。
 */
function clearPacketEditors(): void {
  reqLoadSeq++
  resLoadSeq++
  editor1?.clear()
  editor2?.clear()
  requestText.value = ''
  responseText.value = ''
  emit('rowSelected', null)
}

/** 清空后选中"下一个包"：优先原位置（删除后该位置就是原下一行），否则上一行；空列表则不选 */
function selectNeighborRow(prevIndex: number): void {
  const list: any[] = displayData.value
  if (!list.length) {
    currentRow.value = null
    clearPacketEditors()
    return
  }
  const idx = Math.min(Math.max(prevIndex, 0), list.length - 1)
  const next = list[idx]
  if (next) GetHttpPackSelectRow(next.IdeTraffic)
}

function clearData(): void {
  contextMenuVisible.value = false
  // 清空**源数组**即可：displayData 是 filteredData 的 computed（2026-10-15 起），
  // splice 之后自动重算为空。此前那句 `displayData.value = []` 在改成 computed 后成了
  // 对只读值的写入（Vue 只打印一句告警、不生效），已删除。
  props.HttpTaskListTableData?.splice(0, props.HttpTaskListTableData?.length)
  currentRow.value = null
  clearPacketEditors() // 2026-12-14：两个报文明细框同步清空（原来会残留上一个包）
  scrollTop.value = 0

  if (tableContainerRef.value)
    tableContainerRef.value.scrollTop = 0
}

function deleteSelected(): void {
  contextMenuVisible.value = false

  const checkedIds = new Set(
      displayData.value.filter((r: any) => r.Selected).map((r: any) => r.IdeTraffic)
  )

  // 当前选中行在 displayData 中的位置（删除前记录，删除后同位置就是"下一个包"）
  const currentIde = currentRow.value?.IdeTraffic
  const beforeIndex = currentIde
      ? displayData.value.findIndex((r: any) => r.IdeTraffic === currentIde)
      : -1

  if (checkedIds.size > 0) {
    const before = props.HttpTaskListTableData?.length

    for (let i = props.HttpTaskListTableData?.length - 1; i >= 0; i--) {
      if (checkedIds.has(props.HttpTaskListTableData[i].IdeTraffic)) {
        props.HttpTaskListTableData.splice(i, 1)
      }
    }

    if (currentRow.value && checkedIds.has(currentRow.value.IdeTraffic)) {
      // 2026-12-14：删掉的正是当前选中的包 ⇒ 明细框切到"下一个包"（没有则清空）
      currentRow.value = null
      if (beforeIndex >= 0) selectNeighborRow(beforeIndex)
      else clearPacketEditors()
    }

    Log(`已删除 ${before - props.HttpTaskListTableData?.length} 条`, '', 0)

  } else if (currentRow.value) {

    const idx = props.HttpTaskListTableData.findIndex(
        (r: any) => r.IdeTraffic === currentRow.value.IdeTraffic
    )

    if (idx !== -1) props.HttpTaskListTableData.splice(idx, 1)

    currentRow.value = null
    if (beforeIndex >= 0) selectNeighborRow(beforeIndex)
    else clearPacketEditors()
    Log('已删除当前行', '', 0)

  } else {
    $alert.warning(t('common.tip'), '请先点击或勾选要删除的行')
  }
}

// 获取选中行的 IdeTraffic 数组
function getSelectedIds(): any[] {
  const checked = displayData.value
      .filter((r: any) => r.Selected)
      .map((r: any) => r.IdeTraffic)

  if (checked.length > 0) return checked
  if (currentRow.value) return [currentRow.value.IdeTraffic]
  return []
}

//添加URL地址
async function addUrlSubmit(): Promise<void> {
  const raw = urlInput.value.trim()
  if (!raw) return

  if (props.webTaskConf.TaskIde === "" || props.webTaskConf.TaskIde === null) {
    $alert.error('添加错误', "任务当前任务Id为空,请确认是否连接集群控制器成功后再添加或重启程序后重试!", 3000)
    return
  }

  const result = {
    CommandA: "AddUrl",
    Data: {
      TaskIde: props.webTaskConf.TaskIde,
      AddUrl: raw
    }
  }

  const jsonStr = JSON.stringify(result)
  await window.api?.TcpSend("MainGui", "AddUrl", "", "", jsonStr)

  urlInput.value = ''
}

//重新请求URL地址
async function ReRequest(): Promise<void> {
  const selectedEngineUUID = props.webTaskConf.SelectedEngine

  if (!selectedEngineUUID) {
    $alert.warning(t('NewWebTask.SelectEngineFirst'), t('NewWebTask.SelectNodeFirst'))
    return
  }

  contextMenuVisible.value = false

  const allIde = getSelectedIds()

  const result = {
    CommandA: "ReRequest",
    Data: {
      TaskIde: props.webTaskConf.TaskIde,
      ProxyUrl: props.webTaskConf.CaptureDownProxyAddress,
      HostsContent: props.webTaskConf.HostsContent,
      IdeTraffic: allIde
    }
  }

  const jsonStr = JSON.stringify(result)

  console.log(
      "请求重新访问代理地址:",
      props.webTaskConf.CaptureDownProxyAddress,
      " 数据:",
      jsonStr
  )

  await window.api?.TcpSend("MainGui", "ReRequest", selectedEngineUUID, "", jsonStr)
}


// ================================================================
// 列宽调整
// ================================================================
function onResizeCheckboxCol(event: MouseEvent): void {
  event.preventDefault()
  event.stopPropagation()

  const startClientX = event.clientX
  const startW = checkboxColWidth.value

  function onMove(e: MouseEvent): void {
    checkboxColWidth.value = Math.max(40, startW + (e.clientX - startClientX))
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

function onResizeStart(event: MouseEvent, columnIndex: number): void {
  event.preventDefault()
  event.stopPropagation()

  if (columnIndex < 0 || columnIndex >= tableColumns.length) return

  isResizing.value = true
  resizingColumnIndex.value = columnIndex
  startX.value = event.clientX
  startWidth.value = parseInt(tableColumns[columnIndex].width) || 120

  document.addEventListener('mousemove', onColumnResize)
  document.addEventListener('mouseup', onResizeEnd)
  document.body.style.userSelect = 'none'
  document.body.style.cursor = 'col-resize'
}

function onColumnResize(event: MouseEvent): void {
  if (!isResizing.value || resizingColumnIndex.value === -1) return

  tableColumns[resizingColumnIndex.value].width =
      Math.max(50, startWidth.value + (event.clientX - startX.value)) + 'px'
}

function onResizeEnd(): void {
  isResizing.value = false
  resizingColumnIndex.value = -1

  document.removeEventListener('mousemove', onColumnResize)
  document.removeEventListener('mouseup', onResizeEnd)

  document.body.style.userSelect = ''
  document.body.style.cursor = ''
}

// ================================================================
// 初始化高度
// ================================================================
function initHeights(): void {
  // 2026-11-28：底部新增报文状态栏（.http-pkt-statusbar，约 22px），预留高度 200 → 222
  const h = window.innerHeight - 222
  tableHeight.value = Math.floor(h * 0.6)
  inputAreaHeight.value = Math.floor(h * 0.4)
}

// ================================================================
// 暴露给父组件  获取选中行getSelectedIds的 IdeTraffic返回数组
// ================================================================
defineExpose({ currentRow, getSelectedIds })

// ================================================================
// 生命周期
// ================================================================
onMounted(async (): Promise<void> => {
  await nextTick()

  // 3.567：关掉 useHttpEditor 的内置编辑菜单 —— 本页签有自己的右键菜单（已把标准编辑动作挂进去）
  editor1 = useHttpEditor(editorElement1, { editorHeight: editorHeight.value, editMenu: false })
  editor2 = useHttpEditor(editorElement2, { editorHeight: editorHeight.value, editMenu: false })

  await editor1.createEditor()
  await editor2.createEditor()

  setupEditorContextMenu()
  setTimeout(() => editor1.focus(), 50)

  initHeights()

  document.addEventListener('click', handleClickOutside)
  document.addEventListener('click', handleColumnMenuOutside)
  document.addEventListener('keydown', onEditorCtxEsc, true)
  document.addEventListener('keydown', onTableKeydown)
  document.addEventListener('mouseup', resetGlobalCursor)

  if (window.api) {
    window.api?.onWindowResize(({ height }: any) => {
      if (!isDragging.value) {
        const newH = height - 222   // 200 + 底部报文状态栏约 22px（2026-11-28）
        const ratio = tableHeight.value / (tableHeight.value + inputAreaHeight.value)

        tableHeight.value = Math.floor(newH * ratio)
        inputAreaHeight.value = Math.floor(newH * (1 - ratio))
      }
    })
  }
})

onUnmounted((): void => {
  editor1?.destroyEditor()
  editor2?.destroyEditor()

  clearTimeout(exportSubMenuTimer)

  document.removeEventListener('click', handleClickOutside)
  document.removeEventListener('click', handleColumnMenuOutside)
  document.removeEventListener('keydown', onEditorCtxEsc, true)
  document.removeEventListener('keydown', onTableKeydown)

  clearTimeout(subMenuTimer)

  document.removeEventListener('mouseup', resetGlobalCursor)
})

onBeforeUnmount((): void => {
  document.removeEventListener('mousemove', onDrag)
  document.removeEventListener('mouseup', stopDrag)
  document.removeEventListener('mousemove', onColumnResize)
  document.removeEventListener('mouseup', onResizeEnd)
})
</script>

<style src="@/components/css/NewWebTask/HTTP_ScanUrl.css" scoped></style>
<style src="@/components/css/HlightHttpEditor.css" scoped></style>
