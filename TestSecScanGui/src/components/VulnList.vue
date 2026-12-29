<template>
  <div class="vuln-list-container">
    <nav class="vuln-list-main-navigation">
      <div class="vuln-list-nav-tabs-wrapper">
        <button class="vuln-list-nav-tab" :class="{ 'vuln-list-active': activeMainTab === 'list' }" @click="activeMainTab = 'list'">
          <svg class="vuln-list-tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
          {{ $t('VulnList.Title') }}
        </button>
        <!-- POC 商店（位于 漏洞列表 / 漏洞模板 之间）：浏览/下载 TestSecVulnService 已上架 POC -->
        <button class="vuln-list-nav-tab" :class="{ 'vuln-list-active': activeMainTab === 'pocstore' }" @click="activeMainTab = 'pocstore'">
          <svg class="vuln-list-tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M3 7v10a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V7"/><path d="M3 7a2 2 0 0 1 2-2h3l1 2h10a2 2 0 0 1 2 2"/></svg>
          {{ $t('VulnList.Tab.PocStore') }}
        </button>
        <button class="vuln-list-nav-tab" :class="{ 'vuln-list-active': activeMainTab === 'template' }" @click="activeMainTab = 'template'">
          <svg class="vuln-list-tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>
          {{ $t('VulnList.Field.VulnTemplate') }}
        </button>
        <button class="vuln-list-nav-tab" :class="{ 'vuln-list-active': activeMainTab === 'config' }" @click="activeMainTab = 'config'">
          <svg class="vuln-list-tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg>
          {{ $t('VulnList.Tab.VulnConfig') }}
          <!-- 编辑态胶囊：右键「编辑漏洞」进入的这篇 POC 尚未保存（保存后自动消失，见 editingTabKey） -->
          <span v-if="editingTabKey === 'config'" class="vuln-list-tab-capsule" :title="editingCapsuleTip">
            <span class="vuln-list-tab-capsule-dot"></span>{{ $t('VulnList.Tab.EditingBadge') }}
          </span>
        </button>
        <!-- 主机漏洞模板配置（2026-10-24，位于 漏洞配置 与 Go模板配置 之间） -->
        <button class="vuln-list-nav-tab" :class="{ 'vuln-list-active': activeMainTab === 'hostconfig' }" @click="activeMainTab = 'hostconfig'">
          <svg class="vuln-list-tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
          {{ $t('VulnList.Tab.HostVulnConfig') }}
          <span v-if="editingTabKey === 'hostconfig'" class="vuln-list-tab-capsule" :title="editingCapsuleTip">
            <span class="vuln-list-tab-capsule-dot"></span>{{ $t('VulnList.Tab.EditingBadge') }}
          </span>
        </button>
        <!-- Go 热加载 POC 配置（位于 漏洞配置 右侧） -->
        <button class="vuln-list-nav-tab" :class="{ 'vuln-list-active': activeMainTab === 'goconfig' }" @click="activeMainTab = 'goconfig'">
          <svg class="vuln-list-tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M13 2L3 14h9l-1 8 10-12h-9l1-8z"/></svg>
          {{ $t('VulnList.Tab.GoTemplate') }}
          <!-- 编辑态胶囊：Go 模板与漏洞配置同源，仅按 PocType 落到不同页签 -->
          <span v-if="editingTabKey === 'goconfig'" class="vuln-list-tab-capsule" :title="editingCapsuleTip">
            <span class="vuln-list-tab-capsule-dot"></span>{{ $t('VulnList.Tab.EditingBadge') }}
          </span>
        </button>
        <!-- WASM 模板配置（位于 Go模板 右侧） -->
        <button class="vuln-list-nav-tab" :class="{ 'vuln-list-active': activeMainTab === 'wasmconfig' }" @click="activeMainTab = 'wasmconfig'">
          <svg class="vuln-list-tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="m3.3 7 8.7 5 8.7-5"/><path d="M12 22V12"/></svg>
          {{ $t('VulnList.Tab.WasmTemplate') }}
          <!-- 编辑态胶囊：WASM 模板与漏洞配置同源，仅按 PocType 落到不同页签 -->
          <span v-if="editingTabKey === 'wasmconfig'" class="vuln-list-tab-capsule" :title="editingCapsuleTip">
            <span class="vuln-list-tab-capsule-dot"></span>{{ $t('VulnList.Tab.EditingBadge') }}
          </span>
        </button>
        <!-- 测试验证（yaml/go/wasm 共用，位于 WASM模板 右侧） -->
        <button class="vuln-list-nav-tab" :class="{ 'vuln-list-active': activeMainTab === 'testConfig' }" @click="activeMainTab = 'testConfig'">
          <svg class="vuln-list-tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M9 11l3 3L22 4"/><path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/></svg>
          {{ $t('VulnList.Tab.TestVerify') }}
        </button>
      </div>
    </nav>

    <main class="vuln-list-main-content">
      <!-- 仅显示未上架POC 筛选提示条（开启时展示，可一键清除） -->
      <div v-if="marketOnlyUnlisted" class="vuln-list-market-filter-bar">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/></svg>
        <span>{{ $t('VulnList.Filter.OnlyUnpublished') }}</span>
        <button class="vuln-list-market-filter-clear" @click="toggleMarketOnlyUnlisted">{{ $t('VulnList.Filter.Clear') }}</button>
      </div>
      <!-- 「过滤开关」生效提示条（2026-11-05）：右键菜单任一过滤组激活时展示，一键恢复显示全部。
           不做会"过滤后忘了关"——列表莫名变少而无任何提示。 -->
      <div v-if="hasPocAttributeFilter" class="vuln-list-market-filter-bar">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/></svg>
        <span>{{ pocAttributeFilterSummary }}</span>
        <button class="vuln-list-market-filter-clear" @click="clearPocAttributeFilters">{{ $t('VulnList.Filter.ShowAll') }}</button>
      </div>
      <VulnListPanel
          v-show="activeMainTab === 'list'"
          :scan-category="scanCategoryFilter"
          @set-scan-category="onScanCategoryChange"
          :is-editing-template="!!currentTemplateId"
          :editing-template-name="editingTemplate?.Name"
          :template-modal-mode="templateModalMode" v-model:IsScopeTemplateOnly="IsScopeTemplateOnly"
          :current-page-vulns="currentPageVulns"
          :selected-vuln="selectedVuln"
          :selected-fields="selectedFields"
          :is-all-selected="isAllSelected"
          :current-page="currentPage"
          :total-pages="totalPages"
          :totalVuln="totalVuln"
          :page-size="pageSize"
          :search-text="searchText"
          :active-rule-history="vulnSelectionHistory.filter(s => s.Touched === true)"
          :is-vuln-selected="isVulnSelected"
          :selected-count="selectedCount"
          :is-global-select-all="isGlobalSelectAll"
          :market-statuses="marketStatuses"
          @close-template-editing="exitTemplateEditMode"
          @search="onSearch"
          @select-vuln="selectVuln"
          @toggle-select-all="toggleSelectAll"
          @toggle-select-vuln="toggleSelectVuln"
          @edit-vuln-inline="editVulnInline"
          @delete-vuln="deleteVuln"
          @batch-delete="batchDelete"
          @batch-toggle-status="batchToggleStatus"
          @batch-sign-wasm="batchSignWasm"
          @share-to-market="shareToMarket"
          @refresh-market="refreshMarketCompare"
          @open-filter="openFilterModal"
          @context-menu="showVulnContextMenu"
          @prev-page="previousPage"
          @next-page="nextPage"
          @update:pageSize="onPageSizeChange"
          @remove-rule-layer="handleRemoveRuleLayer"
      />

      <!-- POC 商店（浏览 + 授权下载，下载后直接落盘到控制器 poc 目录） -->
      <PocStorePanel
          v-show="activeMainTab === 'pocstore'"
          @downloaded="onPocStoreDownloaded"
      />

      <VulnTemplatePanel
          v-show="activeMainTab === 'template'"
          :templates="templates"
          :active-viewing-ide="currentViewingIde"
          ref="templatePanelRef" @edit-template="editTemplate"
          @delete-template="deleteTemplate"
          @view-template="viewTemplate"
      />

      <VulnConfigPanel
          v-show="activeMainTab === 'config'"
          :has-selected="!!selectedVuln"
          :VulnConf="VulnConf"
          :poc-languages="pocLanguages"
          @add-vuln="addVuln"
          @edit-vuln="editVuln"
          @clear-config="clearConfig"
          @poc-validation="pocValidation"
          @save-default="saveDefaultConfig"
          @load-default="loadDefaultConfig"
          @save-vuln="saveVuln"
      />

      <!-- 主机漏洞模板配置（2026-10-24，位于 漏洞配置 与 Go模板配置 之间）；
           新增入口按页面定类别（2026-10-26，3.821） -->
      <HostVulnConfigPanel
          v-show="activeMainTab === 'hostconfig'"
          :has-selected="!!selectedVuln"
          :VulnConf="VulnConf"
          :poc-languages="pocLanguages"
          @add-vuln="addVuln('host')"
          @clear-config="clearConfig"
          @edit-vuln="editVuln"
          @save-vuln="saveVuln"
      />

      <!-- Go 热加载 POC 配置 -->
      <VulnGoConfig
          v-show="activeMainTab === 'goconfig'"
          :VulnConf="VulnConf"
          @save-vuln="saveVuln"
      />

      <!-- WASM 模板配置（源码多文件编辑 + 元数据 + 上传构建/签名） -->
      <VulnWasmConfig
          v-show="activeMainTab === 'wasmconfig'"
          :VulnConf="VulnConf"
          @save-vuln="saveVuln"
      />

      <!-- 测试验证（yaml/go/wasm 共用） -->
      <VulnTestConfig
          v-show="activeMainTab === 'testConfig'"
          :VulnConf="VulnConf"
      />
    </main>

    <!-- 右键菜单（ref 供全局 mousedown 捕获判断"点在菜单外"，见 2026-11-05 关闭修复；
         flipSub 由 showVulnContextMenu 实测视口后设置：右缘放不下二级子菜单时朝左展开） -->
    <div v-if="vulnContextMenu.show"
         v-ctx-fit
         ref="vulnCtxMenuEl"
         class="vuln-list-context-menu"
         :class="{ 'vuln-list-ctx-flip-sub': vulnContextMenu.flipSub }"
         :style="{ top: vulnContextMenu.y + 'px', left: vulnContextMenu.x + 'px' }">
      <!-- 刷新列表 -->
      <div class="vuln-list-ctx-item" @click="ctxRefreshVulnList">
        <svg width="13" height="13" viewBox="0 0 24 24"
             fill="none" stroke="currentColor" stroke-width="2">
          <polyline points="23 4 23 10 17 10"/>
          <polyline points="1 20 1 14 7 14"/>
          <path d="M3.51 9a9 9 0 0 1 14.13-3.36L23 10"/>
          <path d="M20.49 15a9 9 0 0 1-14.13 3.36L1 14"/>
        </svg>
        {{ $t('common.refreshList') }}
      </div>
      <div class="vuln-list-ctx-item" @click="ctxToggleSelectAll">
        <svg width="13" height="13" viewBox="0 0 24 24"
             fill="none" stroke="currentColor" stroke-width="2">
          <polyline points="23 4 23 10 17 10"/>
          <polyline points="1 20 1 14 7 14"/>
          <path d="M3.51 9a9 9 0 0 1 14.13-3.36L23 10"/>
          <path d="M20.49 15a9 9 0 0 1-14.13 3.36L1 14"/>
        </svg>
        {{ $t('VulnList.Select.ToggleAll') }}
      </div>
      <div class="vuln-list-ctx-divider"></div>

      <!-- 勾选添加到漏洞模版 -->
      <div class="vuln-list-ctx-item" @click="handleTemplateAction">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/>
          <polyline points="14 2 14 8 20 8"/>
        </svg>
        <span v-if="!currentTemplateId">{{ $t('VulnList.Ctx.AddCheckedToTemplate') }}</span>
        <span v-else-if="templateModalMode === 'edit'">{{ $t('VulnList.Ctx.EditTemplateDetail') }}</span>
        <span v-else-if="templateModalMode === 'view'">{{ $t('VulnList.Ctx.ViewTemplateDetail') }}</span>
      </div>

        <div class="vuln-list-ctx-item vuln-list-ctx-warning" @click="ctxClearAllSelection">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="12" cy="12" r="10"/>

          </svg>
          {{ $t('VulnList.Action.ClearAllChecked') }}
        </div>

        <div class="vuln-list-ctx-divider"></div>

      <!-- POC 市场操作：对比 / 未上架过滤 / 批量分享 -->
      <div class="vuln-list-ctx-item" @click="ctxCompareMarket">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg>
        {{ $t('VulnList.Ctx.CompareAllWithStore') }}
      </div>
      <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': marketOnlyUnlisted }" @click="toggleMarketOnlyUnlisted">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/></svg>
        {{ marketOnlyUnlisted ? $t('VulnList.Filter.OnlyUnpublishedOn') : $t('VulnList.Filter.OnlyUnpublishedShort') }}
      </div>
      <!-- 过滤开关（2026-11-05）：四个单选组（POC 类型/测试深度/特权/启用态），每组内点已选项=取消该组；
           「显示全部」=清空四组，程序重启后默认即显示全部（过滤态不持久化，仅本次会话生效） -->
      <div class="vuln-list-ctx-item vuln-list-ctx-submenu">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/><line x1="10" y1="13" x2="10" y2="21" /><line x1="14" y1="17" x2="14" y2="21"/></svg>
        {{ $t('VulnList.Ctx.FilterToggle') }}
        <span v-if="hasPocAttributeFilter" class="vuln-list-ctx-arrow vuln-list-ctx-arrow-on">●</span>
        <span class="vuln-list-ctx-arrow">›</span>
        <div class="vuln-list-ctx-submenu-panel">
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': !hasPocAttributeFilter }" @click="setPocAttributeFilter('all')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="!hasPocAttributeFilter" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.ShowAll') }}
          </div>
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': filterPocType === 'go' }" @click="setPocAttributeFilter('pocType', 'go')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="filterPocType === 'go'" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.OnlyGo') }}
          </div>
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': filterPocType === 'yaml' }" @click="setPocAttributeFilter('pocType', 'yaml')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="filterPocType === 'yaml'" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.OnlyYaml') }}
          </div>
          <!-- 仅WASM POC（2026-11-07）：控制器 filterByPocAttributes 按 PocType 等值比较，直接透传 wasm -->
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': filterPocType === 'wasm' }" @click="setPocAttributeFilter('pocType', 'wasm')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="filterPocType === 'wasm'" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.OnlyWasm') }}
          </div>
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': filterTestDepth === 'single-dir' }" @click="setPocAttributeFilter('testDepth', 'single-dir')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="filterTestDepth === 'single-dir'" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.DepthDir') }}
          </div>
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': filterTestDepth === 'single-domain' }" @click="setPocAttributeFilter('testDepth', 'single-domain')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="filterTestDepth === 'single-domain'" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.DepthDomain') }}
          </div>
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': filterTestDepth === 'pack' }" @click="setPocAttributeFilter('testDepth', 'pack')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="filterTestDepth === 'pack'" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.DepthPack') }}
          </div>
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': filterPrivilege === '1' }" @click="setPocAttributeFilter('privilege', '1')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="filterPrivilege === '1'" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.OnlyPrivilege') }}
          </div>
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': filterPrivilege === '0' }" @click="setPocAttributeFilter('privilege', '0')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="filterPrivilege === '0'" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.OnlyNonPrivilege') }}
          </div>
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': filterEnabled === '1' }" @click="setPocAttributeFilter('enabled', '1')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="filterEnabled === '1'" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.OnlyEnabled') }}
          </div>
          <div class="vuln-list-ctx-item" :class="{ 'vuln-list-ctx-active': filterEnabled === '0' }" @click="setPocAttributeFilter('enabled', '0')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline v-if="filterEnabled === '0'" points="20 6 9 17 4 12"/>
              <circle v-else cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('VulnList.Filter.OnlyDisabled') }}
          </div>
        </div>
      </div>
      <!-- 批量分享到POC商店：二级菜单（免费 POC=5 积分 / VIP POC=10 积分，审核通过后到账） -->
      <div class="vuln-list-ctx-item vuln-list-ctx-submenu">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8"/><polyline points="16 6 12 2 8 6"/><line x1="12" y1="2" x2="12" y2="15"/></svg>
        {{ $t('VulnList.Ctx.BatchShareToStore') }}
        <span class="vuln-list-ctx-arrow">›</span>
        <div class="vuln-list-ctx-submenu-panel">
          <div class="vuln-list-ctx-item" @click="ctxShareToMarket(0)">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
            {{ $t('VulnList.Share.Free') }}
          </div>
          <div class="vuln-list-ctx-item" @click="ctxShareToMarket(1)">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="m9 12 2 2 4-4"/></svg>
            {{ $t('VulnList.Share.Vip') }}
          </div>
        </div>
      </div>

      <div class="vuln-list-ctx-divider"></div>

      <div class="vuln-list-ctx-item" @click="ctxEditVuln">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
        {{ $t('VulnList.Ctx.EditVuln') }}
      </div>
      <div class="vuln-list-ctx-divider"></div>
      <div class="vuln-list-ctx-item vuln-list-ctx-danger" @click="ctxDeleteVuln">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
        {{ $t('VulnList.Ctx.DeleteVuln') }}
      </div>

      <!-- 插件右键菜单扩展点（vulnList）：宿主按 manifest 声明合并渲染，点击后推送 menu:click -->
      <template v-if="pluginItems.length">
        <div class="vuln-list-ctx-divider"></div>
        <div
            v-for="pi in pluginItems"
            :key="pi.pluginId + ':' + pi.item.id"
            class="vuln-list-ctx-item"
            @click="onPluginMenuClick(pi)"
        >
          {{ pi.item.label }}
        </div>
      </template>
    </div>

    <!-- 字段过滤模态框 -->
    <div v-if="showFilterModal" class="vuln-list-modal-overlay" @click="showFilterModal = false">
      <div class="vuln-list-modal-container" @click.stop>
        <div class="vuln-list-modal-header">
          <h2 class="vuln-list-modal-title">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/></svg>
            {{ $t('VulnList.Filter.FieldFilter') }}
          </h2>
          <button class="vuln-list-modal-close" @click="showFilterModal = false">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          </button>
        </div>
        <div class="vuln-list-modal-body">
          <div class="vuln-list-field-selection">
            <h4 class="vuln-list-selection-title">{{ $t('VulnList.Filter.SelectFields') }}</h4>
            <div class="vuln-list-field-grid">
              <label v-for="field in availableFields" :key="field.key" class="vuln-list-field-option">
                <input type="checkbox" :value="field" v-model="tempSelectedFields">
                <span class="vuln-list-field-opt-label">{{ field.labelKey ? $t(field.labelKey) : field.label }}</span>
              </label>
            </div>
          </div>
        </div>
        <div class="vuln-list-modal-footer">
          <button @click="applyFieldFilter" class="vuln-list-btn vuln-list-btn-success">{{ $t('common.apply') }}</button>
          <button @click="resetFieldFilter" class="vuln-list-btn vuln-list-btn-warning">{{ $t('common.reset') }}</button>
          <button @click="showFilterModal = false" class="vuln-list-btn vuln-list-btn-secondary">{{ $t('common.cancel') }}</button>
        </div>
      </div>
    </div>

    <!-- 模板新增/查看模态框 -->
    <div v-if="showTemplateViewModal" class="vuln-list-modal-overlay">
      <div class="vuln-list-modal-container vuln-template-form-modal" @click.stop>
        <div class="vuln-list-modal-header">
          <h2 class="vuln-list-modal-title">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/>
              <polyline points="14 2 14 8 20 8"/>
            </svg>
            {{
              templateModalMode === 'add'
                  ? $t('VulnList.Action.AddVulnTemplate')
                  : templateModalMode === 'view'
                      ? $t('VulnList.Label.ViewTemplateDetail') + (currentTemplate?.Name || '')
                      : $t('VulnList.Label.EditTemplateDetail') + (currentTemplate?.Name || '')
            }}
          </h2>
          <button class="vuln-list-modal-close" @click="showTemplateViewModal = false">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
              <line x1="18" y1="6" x2="6" y2="18"/>
              <line x1="6" y1="6" x2="18" y2="18"/>
            </svg>
          </button>
        </div>

        <div class="vuln-list-modal-body">

          <div class="vuln-tpl-alert-info">
            <div class="alert-info-icon">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/>
              </svg>
            </div>
            <div class="alert-info-text">
             <span class="highlight-count">{{ AddVulnTemplateMsg }}</span>
            </div>
          </div>

          <div class="vuln-tpl-form-grid">

            <div class="form-group-item col-span-2">
              <label class="form-grid-label">{{ $t('VulnList.Field.TemplateName') }} <span class="required-star">*</span></label>
              <input
                  v-model="editingTemplate.Name"
                  type="text"
                  class="vuln-list-field-input"
                  :readonly="templateModalMode === 'view'"
                  :placeholder="$t('VulnList.Ph.TemplateName')"
              >
            </div>

            <div class="form-group-item">
              <label class="form-grid-label">{{ $t('VulnList.Field.TemplateIde') }}</label>
              <div class="ide-badge-container">
                <input
                    :value="editingTemplate.TemplateIde || currentTemplate?.TemplateIde"
                    type="text"
                    class="vuln-list-field-input text-mono"
                    readonly
                    style="background: #f1f5f9; color: #64748b;"
                >
                <small class="form-text text-muted">{{ $t('VulnList.Hint.SystemCredential') }}</small>
              </div>
            </div>

            <div class="form-group-item">
              <label class="form-grid-label">{{ $t('VulnList.Field.TemplateStructure') }}</label>
              <div class="form-check form-switch custom-switch-layout">
                <input
                    class="form-check-input"
                    type="checkbox"
                    id="isFixedTemplate"
                    v-model="editingTemplate.IsFixed"
                    :disabled="templateModalMode === 'view'"
                >
                <label class="form-check-label checkbox-interactive-label" for="isFixedTemplate">
        <span v-if="editingTemplate.IsFixed" class="text-success-status">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="11" width="18" height="10" rx="2"></rect><path d="M7 11V7a5 5 0 0 1 10 0v4"></path></svg>
          {{ $t('VulnList.TplType.Fixed') }}
        </span>
                  <span v-else class="text-dynamic-status">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"></polyline><polyline points="1 20 1 14 7 14"></polyline><path d="M3.51 9a9 9 0 0 1 14.13-3.36L23 10"></path><path d="M20.49 15a9 9 0 0 1-14.13 3.36L1 14"></path></svg>
          {{ $t('VulnList.TplType.Dynamic') }}
        </span>
                </label>
              </div>
            </div>

            <div class="form-group-item">
              <label class="form-grid-label">{{ $t('VulnList.Field.TemplateType') }}</label>
              <input
                  v-if="templateModalMode === 'view'"
                  type="text"
                  class="vuln-list-field-input"
                  v-model="editingTemplate.VulnType"
                  readonly
              >
              <div v-else class="custom-combobox-wrapper" v-click-outside="() => othSet.showTplTypeMenu = false">
                <div class="custom-combobox-input-group">
                  <input type="text" class="vuln-list-field-input combobox-input" v-model="editingTemplate.VulnType" :placeholder="$t('VulnList.Ph.TypeCombo')" @focus="othSet.showTplTypeMenu = true">
                  <button type="button" class="combobox-arrow-btn" @click.stop="othSet.showTplTypeMenu = !othSet.showTplTypeMenu">
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
                  </button>
                </div>
                <div class="combobox-dropdown-list" v-show="othSet.showTplTypeMenu">
                  <div class="combobox-item" @click="editingTemplate.VulnType = '其他漏洞'; othSet.showTplTypeMenu = false">其他漏洞</div>
                  <div class="combobox-item" @click="editingTemplate.VulnType = 'Web应用安全'; othSet.showTplTypeMenu = false">Web应用安全</div>
                  <div class="combobox-item" @click="editingTemplate.VulnType = '系统基础漏洞'; othSet.showTplTypeMenu = false">系统基础漏洞</div>
                  <div class="combobox-item" @click="editingTemplate.VulnType = '数据库专用漏洞'; othSet.showTplTypeMenu = false">数据库专用漏洞</div>
                  <div class="combobox-item" @click="editingTemplate.VulnType = '互联网边界扫描漏洞'; othSet.showTplTypeMenu = false">互联网边界扫描漏洞</div>
                  <div class="combobox-item" @click="editingTemplate.VulnType = '信创扫描漏洞'; othSet.showTplTypeMenu = false">信创扫描漏洞</div>
                  <div class="combobox-item" @click="editingTemplate.VulnType = '内网扫描漏洞'; othSet.showTplTypeMenu = false">内网扫描漏洞</div>
                  <div class="combobox-item" @click="editingTemplate.VulnType = '主机扫描漏洞'; othSet.showTplTypeMenu = false">主机扫描漏洞</div>
                  <div class="combobox-item" @click="editingTemplate.VulnType = '被动流量扫描漏洞'; othSet.showTplTypeMenu = false">被动流量扫描漏洞</div>
                  <div class="combobox-item" @click="editingTemplate.VulnType = 'POC探测漏洞'; othSet.showTplTypeMenu = false">POC探测漏洞</div>
                </div>
              </div>
            </div>

            <div class="form-group-item">
              <label class="form-grid-label">{{ $t('VulnList.Field.RiskLevel') }}</label>
              <select
                  v-model="editingTemplate.Level"
                  class="vuln-list-field-input select-styled"
                  :disabled="templateModalMode === 'view'"
              >
                <option value="low">{{ $t('VulnList.Level.Low') }}</option>
                <option value="medium">{{ $t('VulnList.Level.Medium') }}</option>
                <option value="high">{{ $t('VulnList.Level.High') }}</option>
                <option value="critical">{{ $t('VulnList.Level.Critical') }}</option>
              </select>
            </div>

            <div class="form-group-item col-span-2">
              <label class="form-grid-label">{{ $t('VulnList.Field.Owner') }}</label>
              <input
                  v-model="editingTemplate.Author"
                  type="text"
                  class="vuln-list-field-input"
                  :readonly="templateModalMode === 'view'"
                  :placeholder="$t('VulnList.Ph.Owner')"
              >
            </div>

            <div class="form-group-item col-span-2">
              <label class="form-grid-label">{{ $t('VulnList.Field.ReferenceLink') }}</label>
              <textarea
                  v-model="editingTemplate.References"
                  class="vuln-list-field-textarea short-textarea"
                  rows="2"
                  :readonly="templateModalMode === 'view'"
                  :placeholder="$t('VulnList.Ph.ReferenceUrl')"
              ></textarea>
            </div>


            <div class="form-group-item col-span-2">
              <label class="form-grid-label">{{ $t('VulnList.Field.TemplateDesc') }}</label>
              <textarea
                  v-model="editingTemplate.Description"
                  class="vuln-list-field-textarea code-styled-textarea"
                  rows="4"
                  :readonly="templateModalMode === 'view'"
                  :placeholder="$t('VulnList.Ph.TemplateUsage')"
              ></textarea>
            </div>

            <div class="form-group-item col-span-2">
              <label class="form-grid-label">{{ $t('common.remarkPlaceholder') }}</label>
              <textarea
                  v-model="editingTemplate.Remark"
                  class="vuln-list-field-textarea short-textarea"
                  rows="2"
                  :readonly="templateModalMode === 'view'"
                  :placeholder="$t('VulnList.Ph.InternalNote')"
              ></textarea>
            </div>

          </div>
        </div>

        <div class="vuln-list-modal-footer">
          <template v-if="templateModalMode !== 'view'">
            <button @click="saveTemplateModal" class="vuln-list-btn vuln-list-btn-success">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" style="margin-right:4px; vertical-align:-1.5px;">
                <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/>
                <polyline points="17 21 17 13 7 13 7 21"/>
                <polyline points="7 3 7 8 15 8"/>
              </svg>
              {{ templateModalMode === 'add' ? $t('VulnList.Action.AddSaveTemplate') : $t('VulnList.Action.EditSaveTemplate') }}
            </button>
            <button @click="showTemplateViewModal = false" class="vuln-list-btn vuln-list-btn-secondary">{{ $t('common.cancel') }}</button>
          </template>
          <template v-else>
            <button @click="showTemplateViewModal = false" class="vuln-list-btn vuln-list-btn-secondary">{{ $t('VulnList.Confirm.Close') }}</button>
          </template>
        </div>
      </div>
    </div>

  </div>
</template>


<script setup lang="ts">
import { useI18n } from 'vue-i18n'
// ref               => 创建基础响应式数据（适用于字符串、数字、数组等）
// reactive          => 创建深层响应式对象（适用于复杂对象）
// computed          => 创建计算属性
// onMounted         => 组件挂载完成生命周期
// onUnmounted       => 组件卸载生命周期
import { ref, reactive, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import VulnListPanel from '@/components/subcomponent/VulnList/VulnListPanel.vue' // 漏洞列表面板组件
import PocStorePanel from '@/components/subcomponent/VulnList/PocStorePanel.vue' // POC 商店面板（浏览/下载已上架 POC）
import VulnTemplatePanel from '@/components/subcomponent/VulnList/VulnTemplatePanel.vue'// 漏洞模板管理面板组件
import VulnConfigPanel from '@/components/subcomponent/VulnList/Vuln_Config_Panel.vue'// 漏洞配置编辑面板组件
import HostVulnConfigPanel from '@/components/subcomponent/VulnList/HostVulnConfigPanel.vue'// 主机漏洞模板配置面板（2026-10-24）
import VulnGoConfig from '@/components/subcomponent/VulnList/VulnGoConfig.vue'// Go 热加载 POC 配置面板
import VulnWasmConfig from '@/components/subcomponent/VulnList/VulnWasmConfig.vue'// WASM 模板配置面板
import VulnTestConfig from '@/components/subcomponent/VulnList/VulnTestConfig.vue'// 测试验证面板（yaml/go 共用）
import tcpBus from '@/components/js/utils/tcpBus'// TCP 事件总线（用于与 Go 后端通信）
import { usePluginContextMenu } from '@/plugin/usePluginContextMenu'
import { eventBus } from '@/components/js/utils/eventBus'// 本地事件总线（组件间通信）
import { $alert } from '@/components/js/utils/alert'
import {safeParseMessage} from "@/components/js/tools";
import { normalizeVulnMultiLang } from '@/utils/vulnLang.ts'// 多语言 POC 取值/规范化工具（2026-09-27）
// 全局弹窗组件
// 定义一个接口，用来存储“每一次搜索/过滤”下的勾选快照

const { t } = useI18n()
interface SelectionSnapshot {
  SearchKey: string;
  SelectAll: boolean;
  IsScopeTemplateOnly: boolean; //标记本次全选/勾选行为是在模板内还是全局库
  AddVulnArr: string[]; // 仅在此搜索词下，手动勾选的 VulnIde
  SubVulnArr: string[]; // 仅在此搜索词下全选后，手动取消勾选的 VulnIde
  Touched: boolean; // 新增：区分t('VulnList.Default.NoAction')与t('VulnList.Action.DeselectAllExplicit')
}

// 用这个数组来维护用户在所有搜索词下的勾选状态
const vulnSelectionHistory = ref<SelectionSnapshot[]>([])
// 动态计算当前搜索词下的快照引用（如果没有就动态建一个）


// ========================= TCP 取消订阅函数 =========================
// 保存 tcpBus.on 返回的取消订阅函数
// 在组件销毁时调用，防止事件重复监听导致内存泄漏
let unsubscribeTcp: any = null
// TCP 连接状态订阅（2026-10-14）：连上即补拉首屏数据，见 ensureFirstScreenData
let unsubTcpStatus: any = null

// ===== 主Tab =====
// 当前激活的主导航标签页
// list      => 漏洞列表
// template  => 漏洞模板
// config    => 漏洞配置
// hostconfig => 主机漏洞模板
const activeMainTab = ref<string>('list')
const currentTemplateId = ref<string>('')// 选中的模版id

// ===== 编辑态（页签胶囊标识）=====
// 「右键 → 编辑漏洞」打开的那一篇 POC 会挂在这里，直到**保存/取消/清空/删除**才置空。
// ⚠️ 不复用 selectedVuln：它是"当前选中的行"，单击任意一行就会变（纯浏览也会变），
// 拿它当"正在编辑"会让胶囊在用户只是点选别的行时到处乱跳。
interface EditingVulnRef { VulnIde: string; Name: string; PocType: string }
const editingVuln = ref<EditingVulnRef | null>(null)
// pendingEditVuln 待进入编辑态的模版（右键「编辑漏洞模版」跳转用，2026-10-16）
//
// 为什么需要它：跳转过来时列表里不一定有那一行（可能不在当前页/当前搜索词），
// 必须等控制器返回列表数据后按 VulnIde 找到行，才能拿到完整行对象（含 PocType）交给
// editVulnInline —— 它负责"选中 + 进编辑态 + 按模版类型路由编辑器"。
// 在数据到达处（GetVulnList）消费一次即清空，避免误伤后续的普通搜索。
const pendingEditVuln = ref<{ ide: string; name: string } | null>(null)

// 正在编辑的这篇 POC 该把胶囊挂在哪个页签上：go → Go模板、wasm → WASM模板、其余(yaml) → 漏洞配置。
// PocType 空值按 yaml 处理 —— 必须与 editVulnInline 的路由口径**逐字一致**，
// 否则会出现"跳到漏洞配置、胶囊却挂在 Go模板"的错位。
const editingTabKey = computed<string>(() => {
  if (!editingVuln.value) return ''
  const kind = String(editingVuln.value.PocType || 'yaml')
  if (kind === 'go') return 'goconfig'
  if (kind === 'wasm') return 'wasmconfig'
  // 主机组件模板（2026-10-24）：编辑胶囊挂在「主机漏洞模板」页签
  if ((editingVuln.value.ScanCategory || 'web') === 'host' && editingVuln.value.HostProbe) return 'hostconfig'
  return 'config'
})

// 胶囊悬浮说明（带上是哪一篇；并告诉用户"保存后自动消失"）
const editingCapsuleTip = computed<string>(() => {
  const v = editingVuln.value
  if (!v) return ''
  return t('VulnList.Tab.EditingTip', { name: v.Name || v.VulnIde || '' })
})

// 统一出口：进入编辑态
function beginEditVuln(vuln: any): void {
  editingVuln.value = {
    VulnIde: String(vuln?.VulnIde || ''),
    Name: String(vuln?.Name || vuln?.VulnName || ''),
    PocType: String(vuln?.PocType || 'yaml'),
  }
}

// 统一出口：退出编辑态（保存成功 / 清空表单 / 新增 / 删除同一条 / 列表刷新）
// 只有一个出口，避免"某条路径忘了清"⇒ 胶囊永久挂在页签上（用户以为还在编辑态）。
function endEditVuln(vulnIde?: string): void {
  if (!editingVuln.value) return
  // 传了 VulnIde 则只清"同一条"（删除别的行不该打断当前编辑）；不传则无条件清
  if (vulnIde && editingVuln.value.VulnIde !== String(vulnIde)) return
  editingVuln.value = null
}
// 是否全选模式
// 💡 替换原本的单体计算属性和变量
const isGlobalSelectAll = computed({
  get: () => currentSnapshot.value.SelectAll,
  set: (val) => { currentSnapshot.value.SelectAll = val }
})

// 全选后被取消的（这里实际是未全选状态下手动增加勾选的漏洞）
const addVulnArr = computed({
  get: () => currentSnapshot.value.AddVulnArr,
  set: (val) => { currentSnapshot.value.AddVulnArr = val }
})
// 取消全选后被单独勾选的（这里实际是全选状态下手动排除勾选的漏洞）
const subVulnArr = computed({
  get: () => currentSnapshot.value.SubVulnArr,
  set: (val) => { currentSnapshot.value.SubVulnArr = val }
})
// ===== 漏洞列表状态 =====
// 搜索关键字
const searchText = ref<string>('')
const currentPage = ref<number>(1)// 当前页码
const pageSize = ref<number>(20)// 每页显示数量
const selectedVuln = ref<any>(null)// 当前选中的漏洞对象（单选）
// POC 模板列表扫描类别过滤（2026-10-24）：''=全部 web/host 分类切换；随 GetVulnList 请求下发控制器侧过滤
const scanCategoryFilter = ref<string>('')
const vulnerabilities = ref<any[]>([])// 所有漏洞数据列表
const totalVuln = ref(0)//漏洞总条数
const totalPages = ref<number>(1)

const AddVulnTemplateMsg = ref<string>('')//添加漏洞模版提示

const IsScopeTemplateOnly = ref<boolean>(true); // 默认选范围内

// 回调子组件中的函数 声明与标签上 ref 同名的变量
const templatePanelRef = ref<InstanceType<typeof VulnTemplatePanel> | null>(null)

//已选择项计算
const selectedCount = computed(() => {
  if (isGlobalSelectAll.value) {
    return totalVuln.value - subVulnArr.value.length
  }

  return addVulnArr.value.length
})


// 漏洞列表中可显示的字段
// ⚠️ 存 labelKey 而不是译文：selectedFields / tempSelectedFields 是普通 ref，若在这里调 t()，
// 译文会被固定在 setup 那一刻，切语言后表头不重译（真实缺陷：英文模式下 POC 模板列表表头仍是中文）。
// 译文在模板里由 $t(labelKey) 现算；label 只留给 ID 这类各语言通用、无需翻译的列名。
// 注：ID（行号）与漏洞ID（VulnIde）是 VulnListPanel 的**固定列**（表头左侧，模板类型两旁），
// 不在此列——放这里会与固定列重复渲染成两列。
const availableFields = computed<any[]>(() => ([
  // 模版分类列（2026-10-25）：胶囊区分 主机漏洞模板 / Web 应用模板；与名称列解耦（原徽章移出名称列）
  { key: 'ScanCategory', labelKey: 'VulnList.Field.TemplateCategory', width: '120px' },
  { key: 'Name',         labelKey: 'common.vulnName', width: '200px' },
  { key: 'CVEId',       labelKey: 'common.vulnId',  width: '120px' },
  { key: 'Enabled',      labelKey: 'VulnList.Field.Enabled', width: '100px' },
  { key: 'PrivilegeVuln',      labelKey: 'VulnList.Field.PrivilegedVuln', width: '100px' },
  { key: 'PocArray',     labelKey: 'VulnList.Field.PocArray', width: '100px' },
  { key: 'Level',        labelKey: 'VulnList.Field.VulnLevel', width: '100px' },
  { key: 'Applicability', labelKey: 'VulnList.Field.Applicability', width: '150px' },
  { key: 'Verification', labelKey: 'VulnList.Field.VerifyStatus', width: '100px' },
  { key: 'WasmSourceLang', labelKey: 'common.sourceLanguage', width: '90px' },
  { key: 'Description',  labelKey: 'common.vulnDesc', width: '300px' },
  { key: 'Solution',     labelKey: 'common.fixAdvice', width: '300px' }
]))
// 默认显示字段（2026-11-07，用户口径：默认显示**全部**列——齿轮弹窗里可取消勾选）
const defaultSelectedFields = availableFields.value
// 列显示持久化（2026-11-07）：localStorage 记住用户勾选（key 校验防字段清单变更后残留脏键）
const COLUMN_PREF_KEY = 'vulnList.selectedFields'
const columnKeysOf = (fields: any[]): string[] => fields.map((f: any) => String(f.key))
function loadSelectedFields(): any[] {
  try {
    const raw = localStorage.getItem(COLUMN_PREF_KEY)
    if (!raw) return [...defaultSelectedFields]
    const keys = new Set<string>(JSON.parse(raw))
    const valid = availableFields.value.filter((f: any) => keys.has(String(f.key)))
    return valid.length ? valid : [...defaultSelectedFields]
  } catch {
    return [...defaultSelectedFields]
  }
}
function saveSelectedFields(fields: any[]): void {
  try { localStorage.setItem(COLUMN_PREF_KEY, JSON.stringify(columnKeysOf(fields))) } catch { /* 存储不可用忽略 */ }
}
const selectedFields = ref<any[]>(loadSelectedFields())// 当前实际显示的字段
const tempSelectedFields = ref<any[]>([...selectedFields.value])// 字段过滤弹窗中的临时字段
const showFilterModal = ref<boolean>(false)// 是否显示字段过滤弹窗
const currentViewingIde = ref<string>('');

// ===== POC 市场状态 =====
// 本地 POC 与市场判重对比结果缓存（vulnIde → {status: published/none/unknown, ...}）
const marketStatuses = ref<Record<string, any>>({})
const marketLoggedIn = ref<boolean>(false)  // 当前是否已登录 POC 市场（控制器会话）
const pendingShareAfterLogin = ref<boolean>(false) // 登录成功后自动重试分享
const pendingShareVip = ref<number>(0) // 待重试分享的档位（0=免费 1=VIP）：登录后重试必须保持同一档位
const marketOnlyUnlisted = ref<boolean>(false)     // 仅显示未上架POC：true=只显示云端市场不存在的本地漏洞（控制器分页前过滤）

// ===== 右键菜单「过滤开关」（2026-11-05）：四个独立单选组，控制器分页前过滤 =====
// 每组空值=该组不过滤；四组全空=「显示全部」。过滤态不持久化——程序重启后默认显示全部。
const filterPocType = ref<string>('')     // 'go'=仅Go模版 'yaml'=仅YAML模版 'wasm'=仅WASM模版 ''(全部)
const filterTestDepth = ref<string>('')   // 'single-dir'=仅目录扫描 'single-domain'=仅域名扫描 'pack'=仅完整参数包替换 ''(全部)
const filterPrivilege = ref<string>('')   // '1'=仅特权漏洞 '0'=仅非特权漏洞 ''(全部)
const filterEnabled = ref<string>('')     // '1'=仅启用 '0'=仅停用 ''(全部)

const hasPocAttributeFilter = computed<boolean>(() =>
    !!(filterPocType.value || filterTestDepth.value || filterPrivilege.value || filterEnabled.value)
)

// 提示条摘要（复用各菜单项文案键；切语言后 computed 现算会跟着重译）
const pocAttributeFilterSummary = computed<string>(() => {
  const parts: string[] = []
  if (filterPocType.value) parts.push(t(filterPocType.value === 'go' ? 'VulnList.Filter.OnlyGo' : filterPocType.value === 'wasm' ? 'VulnList.Filter.OnlyWasm' : 'VulnList.Filter.OnlyYaml'))
  if (filterTestDepth.value) parts.push(t(filterTestDepth.value === 'single-dir' ? 'VulnList.Filter.DepthDir' : filterTestDepth.value === 'single-domain' ? 'VulnList.Filter.DepthDomain' : 'VulnList.Filter.DepthPack'))
  if (filterPrivilege.value) parts.push(t(filterPrivilege.value === '1' ? 'VulnList.Filter.OnlyPrivilege' : 'VulnList.Filter.OnlyNonPrivilege'))
  if (filterEnabled.value) parts.push(t(filterEnabled.value === '1' ? 'VulnList.Filter.OnlyEnabled' : 'VulnList.Filter.OnlyDisabled'))
  return parts.join(' | ')
})

// 过滤开关点击：group='all' 清空四组（显示全部）；同组点已选项=取消该组过滤，点未选项=切换
function setPocAttributeFilter(group: string, value?: string): void {
  closeVulnContextMenu()
  if (group === 'all') {
    filterPocType.value = ''
    filterTestDepth.value = ''
    filterPrivilege.value = ''
    filterEnabled.value = ''
  } else if (group === 'pocType') {
    filterPocType.value = filterPocType.value === value ? '' : String(value)
  } else if (group === 'testDepth') {
    filterTestDepth.value = filterTestDepth.value === value ? '' : String(value)
  } else if (group === 'privilege') {
    filterPrivilege.value = filterPrivilege.value === value ? '' : String(value)
  } else if (group === 'enabled') {
    filterEnabled.value = filterEnabled.value === value ? '' : String(value)
  }
  currentPage.value = 1
  LoadVulnList(1, searchText.value, currentTemplateId.value)
}

// 提示条「显示全部」按钮：清空四组并回到第一页重新拉取
function clearPocAttributeFilters(): void { setPocAttributeFilter('all') }
// POC 支持语言清单（漏洞配置编辑器语言下拉框数据源；控制器 GetPocLanguageList 返回，2026-09-27）
const pocLanguages = ref<string[]>(['cn', 'en'])

// ===== 统一漏洞表单 (首字母大写对齐Go结构体) =====
// 创建一个默认请求配置对象
// 每次调用都会返回全新对象，避免引用污染
const EMPTY_REQUEST = (): any => ({
  Method:           'GET',  // HTTP 请求方法
  Url:              '',  // 请求 URL
  Headers:          '',  // 请求头
  PostData:         '',  // POST 请求数据
  AdditionalParams: '',  // 附加参数
  Remark:           ''  // 备注
})

// 创建默认响应匹配规则
const EMPTY_MATCH_RULE = (): any => ({
  MatchType:        'text',  // 匹配类型
  ResponseIndex:    0,  // 响应索引
  Target:           'body',  // 匹配目标（body/header）
  Condition:        'contains',  // 匹配条件
  Content:          '',  // 匹配内容
  AdditionalParams: ''  // 附加参数
})

// 创建默认漏洞配置对象
// 字段名首字母大写，用于与 Go 结构体保持一致
const EMPTY_VULN_FORM = (): any => ({
  Id:               0,
  VulnIde: '',  // 唯一标识
  Name:             '',  // 漏洞名称
  CVEId:           '',  // 漏洞CVE/CNVD等编号
  Enabled:          true,  // 是否启用
  PrivilegeVuln: 0,//特权漏洞
  ScanCategory:    'web', // 扫描类别（2026-10-24）：web=Web 漏洞模板 host=主机漏洞模板
  DetectMethod:    'real-poc', // 检测方式（2026-11-01）：real-poc=真实 POC 探测 version-fingerprint=版本指纹检测
  HostProbe:       null,   // 组件协议解析探针（2026-10-24）：非空即主机组件模板
  HostRules:       [],     // 组件 CVE 版本区间规则
  Level:            'medium',  // 漏洞等级
  RequestConfigs: [EMPTY_REQUEST()],  // 请求配置列表
  MatchRules: [EMPTY_MATCH_RULE()],  // 匹配规则列表
  TestDepth:        'single-dir',  // 测试深度
  Verification:     'unverified',  // 验证状态
  Author:           '',  // 作者
  CweId:            '',  // CWE 编号
  CvssScore:        '',  // CVSS 分数
  Fingerprint:      '',  // 指纹
  // 适用性标签（2026-10-22 网站指纹与 POC 智能过滤）
  Lang:             [],  // 适用语言（php/aspx/java/all...）
  Tech:             [],  // 适用框架/组件/服务器（wordpress/thinkphp/spring/nginx...）
  Tags:             [],  // 自由标签（不参与过滤）
  TagStatus:        'untagged', // untagged/auto/ai/manual/reviewed
  TagSource:        '',  // 标注来源
  CvssVector:       '',  // CVSS 向量
  AffectedProducts: '',  // 影响产品
  Description:      '', // 漏洞描述
  Solution:         '',  // 修复建议
  References:       '',  // 参考链接
  DefaultLanguage:  'cn', // 基准语言（2026-09-27 单文件多语言：Languages 缺失时的回退语言）
  Languages:        {},  // 多语言文本块（键=语言码，值={Name,Description,Solution,AffectedProducts}）
  PocArray:         [], // POC 数组
  PocType:          'yaml', // POC 类型: yaml=YAML模板 go=Go热加载插件 wasm=WASM插件
  GoSource:         '', // Go 热加载 POC 源码
  // 测试配置
  TestConfig: {
    RequestSource: 'original',
    ForceHttps:    false,
    EngineNode:    'local',
    RequestData:   '',
    ResponseData:  ''
  }
})
// 使用 reactive 保证深层响应
const VulnConf = reactive<any>(EMPTY_VULN_FORM())

// 将数据填充到 VulnConf（替换所有字段）
// 将指定漏洞数据填充到 VulnConf 中
// 用于编辑漏洞、查看漏洞等场景
function fillVulnConf(data: any): void {
  const empty = EMPTY_VULN_FORM()
  const source = (data && Object.keys(data).length > 0) ? data : empty
  // 逐个赋值基础字段，保持响应式
  VulnConf.Id               = source.Id ?? empty.Id
  VulnConf.VulnIde          = source.VulnIde ?? empty.VulnIde
  VulnConf.Name             = source.Name ?? empty.Name
  VulnConf.CVEId            = source.CVEId ?? empty.CVEId
  VulnConf.Enabled          = source.Enabled ?? empty.Enabled
  VulnConf.PrivilegeVuln    = Number(source.PrivilegeVuln ?? 0)  // 强制 number
  VulnConf.ScanCategory    = source.ScanCategory || 'web' // 扫描类别（旧数据空值兜底 web）
  VulnConf.DetectMethod    = source.DetectMethod || 'real-poc' // 检测方式（旧数据空值兜底 real-poc）
  VulnConf.HostProbe       = source.HostProbe ? JSON.parse(JSON.stringify(source.HostProbe)) : null
  VulnConf.HostRules       = Array.isArray(source.HostRules) ? JSON.parse(JSON.stringify(source.HostRules)) : []
  VulnConf.Level            = source.Level ?? empty.Level
  VulnConf.TestDepth        = source.TestDepth ?? empty.TestDepth
  VulnConf.Verification     = source.Verification ?? empty.Verification
  VulnConf.Author           = source.Author ?? empty.Author
  VulnConf.CweId            = source.CweId ?? empty.CweId
  VulnConf.CvssScore        = source.CvssScore ?? empty.CvssScore
  VulnConf.Fingerprint      = source.Fingerprint ?? empty.Fingerprint
  // 适用性标签：数组深拷贝，保证编辑表单的增删不污染原始列表对象
  VulnConf.Lang             = Array.isArray(source.Lang) ? [...source.Lang] : []
  VulnConf.Tech             = Array.isArray(source.Tech) ? [...source.Tech] : []
  VulnConf.Tags             = Array.isArray(source.Tags) ? [...source.Tags] : []
  VulnConf.TagStatus        = source.TagStatus || 'untagged'
  VulnConf.TagSource        = source.TagSource || ''
  VulnConf.CvssVector       = source.CvssVector ?? empty.CvssVector
  VulnConf.AffectedProducts = source.AffectedProducts ?? empty.AffectedProducts
  VulnConf.Description      = source.Description ?? empty.Description
  VulnConf.Solution         = source.Solution ?? empty.Solution
  VulnConf.References       = source.References ?? empty.References
  VulnConf.Confidence       = source.Confidence ?? empty.Confidence ?? 80
  VulnConf.DefaultLanguage  = source.DefaultLanguage ?? empty.DefaultLanguage
  // 多语言文本块深拷贝 + 规范化（旧数据平面字段迁入语言块，保证编辑表单语言块始终可写）
  VulnConf.Languages        = JSON.parse(JSON.stringify(source.Languages ?? {}))
  normalizeVulnMultiLang(VulnConf)
  VulnConf.PocArray         = Array.isArray(source.PocArray) ? [...source.PocArray] : []
  VulnConf.PocType          = source.PocType ?? 'yaml'  // POC 类型: yaml / go / wasm
  VulnConf.GoSource         = source.GoSource ?? ''     // Go 热加载 POC 源码
  // WASM 模板专用字段（编辑时从控制器远程拉取的源码树 / 签名状态）
  VulnConf.SourceFiles      = Array.isArray(source.SourceFiles) ? [...source.SourceFiles] : []
  VulnConf.WasmDirPath      = source.WasmDirPath ?? ''
  VulnConf.WasmSourceDir    = source.WasmSourceDir ?? ''
  VulnConf.SignStatus       = source.SignStatus ?? ''
  VulnConf.SignSource       = source.SignSource ?? ''

  // TestConfig 子对象逐字段赋值
  VulnConf.TestConfig.RequestSource = source.TestConfig?.RequestSource ?? 'original'
  VulnConf.TestConfig.ForceHttps    = source.TestConfig?.ForceHttps ?? false
  VulnConf.TestConfig.EngineNode    = source.TestConfig?.EngineNode ?? 'local'
  VulnConf.TestConfig.RequestData   = source.TestConfig?.RequestData ?? ''
  VulnConf.TestConfig.ResponseData  = source.TestConfig?.ResponseData ?? ''

  // 数组用 splice 保持响应式引用
  const reqs = (Array.isArray(source.RequestConfigs) && source.RequestConfigs.length > 0)
      ? JSON.parse(JSON.stringify(source.RequestConfigs))
      : [EMPTY_REQUEST()]
  VulnConf.RequestConfigs.splice(0, VulnConf.RequestConfigs.length, ...reqs)

  const rules = (Array.isArray(source.MatchRules) && source.MatchRules.length > 0)
      ? JSON.parse(JSON.stringify(source.MatchRules))
      : [EMPTY_MATCH_RULE()]
  VulnConf.MatchRules.splice(0, VulnConf.MatchRules.length, ...rules)
}
// ===== 模板状态 =====
const templates = ref<any[]>([])
const showTemplateViewModal = ref<boolean>(false)
const templateModalMode = ref<string>('add')
const editingTemplate = ref<any>({
  TemplateIde: '',
  Name: '',
  VulnType: 'web',
  Level: 'medium',
  Description: '',
  IsFixed: false,
  Author: '',
  References: '',
  Remark: ''
})// 当前正在编辑的模板

const currentTemplate = ref<any>(null)
const templateVulnSearchText = ref<string>('')
const selectedTemplateVulns = ref<any[]>([])
const tplVulnPage = ref<number>(1)
// 💡 核心修复：确保有 othSet 对象，且包含 showTplTypeMenu 开关
const othSet = reactive({
  showGuiFontMenu: false,  // 之前界面字体下拉用到的
  showTplTypeMenu: false   // 本次漏洞模板类型下拉需要用到的
})
// ===== 右键菜单 =====
const vulnContextMenu = ref<any>({ show: false, x: 0, y: 0, vuln: null, flipSub: false })

// currentPageVulns：当前页需要显示的数据
const currentPageVulns = computed(() => {
  return vulnerabilities.value
})

// isAllSelected：当前页是否已经全选
// 🚀 改造后：前端彻底退化，直接用每一行的真实 Checked 字段进行全集断言
const isAllSelected = computed(() => {
  // 如果当前页表格里根本没有漏洞数据，直接返回不全选
  if (vulnerabilities.value.length === 0) return false

  // 检查当前页 vulnerabilities 里的每一行，是不是每一个的 Checked 都是 true
  return vulnerabilities.value.every(v => !!v.Checked)
})

// ===== 漏洞列表操作 =====
//刷新列表
function ctxRefreshVulnList(): void {
  LoadVulnList(currentPage.value,searchText.value,currentTemplateId.value)
  closeVulnContextMenu()
}

// 搜索漏洞列表
function onSearch(text:string) {
  searchText.value = text
  currentPage.value = 1
  console.log("搜索按钮被点击了2")
  LoadVulnList(1,searchText.value,currentTemplateId.value)
}

// ===== 从扫描结果树「跳转到POC模板列表」（2026-09-24） =====
// 由 ScanResult.vue 右键漏洞节点/URL 节点后经 eventBus 广播，载荷 { vulnIde, vulnName, keyword, taskIde }。
//
// 三件事（缺一都会让用户看到"跳过来了但没搜到"）：
//  1. **切到「POC模板列表」子页签**（`activeMainTab='list'`，其导航标题即 `VulnList.Title`="POC模板列表"）；
//  2. **重置模板范围**：若用户此前停在某个模板的编辑态（`IsScopeTemplateOnly=true` + `currentTemplateId`
//     有值），搜索会被限制在那个模板内部（`LoadVulnList` 里 `finalTemplateId = IsScopeTemplateOnly ? TemplateId : ""`），
//     结果经常为空。跳到全局库并对全局搜索才是"找这个 POC"的预期语义；
//  3. **把关键词写进搜索框并立即检索**（`searchText` 同时喂给 `VulnListPanel` 的 `localSearch`，
//     输入框会同步显示，用户能直接看到搜的是什么）。
//
// 清空 `vulnSelectionHistory` 的理由：勾选快照按搜索词分组，带进旧快照会让控制器重算的
// 勾选态与新搜索词错配（表现为"搜出来的条目莫名被打勾"）。跳转是"重新开始一次检索"的语义，
// 故与 `resetSelectionAllStatus()` 保持一致的干净锚点。
function applyPocTemplateJump(payload: any): void {
  const keyword = String(payload?.keyword || payload?.vulnIde || payload?.vulnName || '').trim()
  if (!keyword) return

  activeMainTab.value = 'list'

  IsScopeTemplateOnly.value = false
  currentTemplateId.value = ''
  currentTemplate.value = null
  templateModalMode.value = 'add'
  vulnSelectionHistory.value = [{
    SearchKey: keyword,
    IsScopeTemplateOnly: false,
    SelectAll: false,
    AddVulnArr: [],
    SubVulnArr: [],
    Touched: false
  }]

  // 编辑模式（右键「编辑漏洞模版」）：搜到该行后**直接进编辑态**，
  // 由 editVulnInline 按 row.PocType 分流到「漏洞配置 / Go 模板 / WASM 模板」。
  // 注意：不能在这里直接调 editVulnInline —— 此刻列表里可能还没有那一行（未在本页/未搜索），
  // 故登记 pending，等 GetVulnList 数据到达时消费（一次性）。
  pendingEditVuln.value = payload?.edit === true
      ? { ide: String(payload?.vulnIde || '').trim(), name: String(payload?.vulnName || '').trim() }
      : null

  onSearch(keyword)
}

//上一页
function previousPage() {
  if (currentPage.value > 1) {
    LoadVulnList(currentPage.value - 1,searchText.value,currentTemplateId.value)
  }
}
//下一页
function nextPage() {
  if (currentPage.value < totalPages.value) {
    LoadVulnList(currentPage.value + 1,searchText.value,currentTemplateId.value)
  }
}

//切换每页显示的数据条数
function onPageSizeChange(val:number) {
  pageSize.value = val
  currentPage.value = 1
  LoadVulnList(1,searchText.value,currentTemplateId.value)
}

// 当用户点击标签上的 X 时，精准剥离该检索词下的所有规则状态
async function handleRemoveRuleLayer(searchKey: string): Promise<void> {
  console.log(`准备剥离检索词规则图层: [${searchKey}]`);

  // 1. 从多维选择历史中，把属于这个关键字的规则完全剔除
  vulnSelectionHistory.value = vulnSelectionHistory.value.filter(
      s => s.SearchKey !== searchKey
  );

  // 2. 联动策略：如果用户点掉的恰好是他眼前的搜索词，我们顺便把输入框清空、重置状态
  if (searchText.value === searchKey) {
    searchText.value = '';
    // 重置当前页码
    currentPage.value = 1;
  }

  // 3. 稳妥起见：如果规则链被用户全删光了，自动执行一次干净的默认基准初始化
  if (vulnSelectionHistory.value.length === 0) {
    vulnSelectionHistory.value = [{
      SearchKey: '',
      IsScopeTemplateOnly: IsScopeTemplateOnly.value,
      SelectAll: false,
      AddVulnArr: [],
      SubVulnArr: [],
      Touched: false // 空气袋，默认不激活、不渲染
    }];
  }

  // 4. 核心：由于规则被动态剥离了，必须立刻通知 Go 后端以全新的选择链重算当前页的 Checked 勾选态
  await LoadVulnList(currentPage.value, searchText.value, currentTemplateId.value);

  $alert.success(t('VulnList.Alert.RuleUninstalled'), `已成功剔除关键字 "${searchKey}" 派生的规则图层`);
}
// 扫描类别切换（2026-10-24）：回第一页重拉
function onScanCategoryChange(cat: string): void {
  if (scanCategoryFilter.value === cat) return
  scanCategoryFilter.value = cat
  LoadVulnList(1, searchText.value, currentTemplateId.value)
}

//LoadVulnList 发送指令漏洞列表获取分页数据
//  LoadVulnList 函数，内部自动根据范围状态决定传不传 TemplateId
async function LoadVulnList(page: number, keyword = searchText.value, TemplateId: string) {
  //  核心安全策略：如果用户没勾选“仅看模板”，不管外面传了什么，统统强制清空，查全局！
  const finalTemplateId = IsScopeTemplateOnly.value ? TemplateId : ""
  //使用我们完美的清洗拦截器获取标准干净数据
  const calcCondition = getSelectedParams();
  const result = {
    CommandA: "GetVulnList",
    Data: {
      Page: page,
      PageSize: pageSize.value,
      Search: keyword ?? "",
      MarketOnlyUnlisted: marketOnlyUnlisted.value, // 仅显示未上架POC（控制器在分页前过滤，总数/分页全量正确）
      FilterPocType: filterPocType.value,           // 过滤开关：POC 类型（go/yaml，空=全部；控制器分页前过滤）
      FilterTestDepth: filterTestDepth.value,       // 过滤开关：测试深度（single-dir/single-domain/pack，空=全部）
      FilterPrivilege: filterPrivilege.value,       // 过滤开关：特权（"1"仅特权/"0"仅非特权，空=全部）
      FilterEnabled: filterEnabled.value,           // 过滤开关：启用（"1"仅启用/"0"仅停用，空=全部）
      SelectionHistory: calcCondition.SelectionHistory,
      TemplateId: finalTemplateId ?? "", // 使用处理后的最终 ID
      ScanCategory: scanCategoryFilter.value // 扫描类别过滤（2026-10-24）：空=全部 web/host
    }
  }

  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
}
//勾选添加漏洞模版
async function addToTemplateInit(TemplateIde: string) {
  //使用我们完美的清洗拦截器获取标准干净数据
  const calcCondition = getSelectedParams();

  const result = {
    CommandA: "AddVulnToTemplateInit",
    Data: {
      TemplateIde: TemplateIde,
      SelectionHistory: calcCondition.SelectionHistory, // 🚀 享受强力清洗
      SearchKey: calcCondition.SearchKey
    }
  }

  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
  closeVulnContextMenu()
}


//勾选编辑或查看漏洞模版
async function EditVulnToTemplateInit(TemplateIde: string) {
  // 使用我们完美的清洗拦截器获取标准干净数据
  const calcCondition = getSelectedParams();

  const result = {
    CommandA: "EditVulnToTemplateInit",
    Data: {
      TemplateIde: TemplateIde,
      SelectionHistory: calcCondition.SelectionHistory,
      SearchKey: calcCondition.SearchKey,
      IsScopeTemplateOnly: IsScopeTemplateOnly.value
    }
  }

  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
  closeVulnContextMenu()
}

// 🚀 退化后的兼容外壳，不再包含任何多维快照历史状态机循环
function isVulnSelected(vuln: any): boolean {
  // 1. 前置防线：如果是 null 或 undefined 直接返回未选中
  if (!vuln) return false;

  // 2. 如果传过来的是完整的漏洞对象
  if (typeof vuln === 'object') {
    return !!vuln.Checked;
  }

  // 3. 如果传过来的是 VulnIde 字符串，去列表里反查
  const target = vulnerabilities.value.find(v => v.VulnIde === vuln);
  return target ? !!target.Checked : false;
}


// 选中漏洞
function selectVuln(vuln: any): void {
  selectedVuln.value = vuln || null
  fillVulnConf(vuln || EMPTY_VULN_FORM())
}
// 全选/取消全选当前页
// 父组件中的逻辑参考
// 【修复全选逻辑】
//  勾选状态只保存在本地快照（vulnSelectionHistory）里，随后续列表/批量操作请求的
//  SelectionHistory 一起下发给控制器。**不要**在这里另发 ToggleBatchSelectAll：
//  控制器从未注册该指令（日志里会留下「命令未找到: MainGui/ToggleBatchSelectAll」），
//  而且即使注册也是重复下发同一份状态。
function toggleSelectAll(): void {
  const newState = !isAllSelected.value; // 以页面真实勾选状态为准

  if (!searchText.value) {
    const keepScope = IsScopeTemplateOnly.value
    // 只清空当前 scope 下的历史，保留另一个 scope（如果存在）的规则
    vulnSelectionHistory.value = vulnSelectionHistory.value.filter(
      s => s.IsScopeTemplateOnly !== keepScope
    )
    // 🚀 关键修复：空关键字 = 整个漏洞库范围，这次操作是“重新定义全局基准”，
    // 必须清空所有搜索词下积累的局部规则（否则旧的排除/添加清单会作为“幽灵规则”
    // 跟新基准一起发给后端，导致部分漏洞勾选状态对不上）
    vulnSelectionHistory.value = [{
      SearchKey: '',
      IsScopeTemplateOnly: IsScopeTemplateOnly.value,
      SelectAll: newState,
      AddVulnArr: [],
      SubVulnArr: [],
      Touched: true
    }]
  } else {
    // 非空关键字：只重置当前搜索范围这一条快照，
    // 因为“全选/取消全选”本身已经覆盖了该范围内所有行，
    // 之前在这个范围内积累的单点例外（Add/Sub）已经不再有意义，必须清空
    const snap = currentSnapshot.value
    snap.SelectAll = newState
    snap.AddVulnArr = []
    snap.SubVulnArr = []
    snap.Touched = true
  }

  // 同步 UI 绑定用的 computed（此时 currentSnapshot 已经能正确命中上面写入的快照）
  isGlobalSelectAll.value = newState;

  vulnerabilities.value = vulnerabilities.value.map(v => {
    v.Checked = newState;
    return v;
  });

  closeVulnContextMenu();
}

// 根据当前 scope，找该 scope 下"无搜索词"基准快照的 SelectAll，作为新搜索词快照的继承默认值
function getBaseSelectAllForScope(isScope: boolean): boolean {
  const base = vulnSelectionHistory.value.find(
      s => s.SearchKey === "" && s.IsScopeTemplateOnly === isScope
  )
  return base ? base.SelectAll : false
}

const currentSnapshot = computed<SelectionSnapshot>(() => {
  const key = searchText.value || "";
  const isScope = IsScopeTemplateOnly.value;
  let snap = vulnSelectionHistory.value.find(
      s => s.SearchKey === key && s.IsScopeTemplateOnly === isScope
  )

  if (!snap) {
    // 非空搜索词的初始 SelectAll 要继承基准规则，
    // 否则和界面实际展示的勾选状态(由后端按全局规则算出)脱节，
    // 导致 toggleSelectVuln 往错误的数组里写入变成空操作
    const inheritedSelectAll = key === "" ? false : getBaseSelectAllForScope(isScope)
    snap = {
      SearchKey: key,
      IsScopeTemplateOnly: isScope,
      SelectAll: inheritedSelectAll,
      AddVulnArr: [],
      SubVulnArr: [],
      Touched: false
    }
    vulnSelectionHistory.value.push(snap)
  }
  return snap
})

// 单独切换某个漏洞选中状态（多维快照终极穿透版）
async function toggleSelectVuln(vulnIde: string): Promise<void> {
  const target = vulnerabilities.value.find(v => v.VulnIde === vulnIde);
  if (!target) return;

  target.Checked = !target.Checked;

  //把这次单点切换真正落到当前搜索词快照的 Add/Sub 数组里
  const snap = currentSnapshot.value;
  snap.Touched = true;

  if (snap.SelectAll) {
    // 全选模式下：取消勾选 = 加入排除清单；重新勾选 = 从排除清单移除
    const idx = snap.SubVulnArr.indexOf(vulnIde);
    if (!target.Checked) {
      if (idx === -1) snap.SubVulnArr.push(vulnIde);
    } else {
      if (idx > -1) snap.SubVulnArr.splice(idx, 1);
    }
  } else {
    // 非全选模式下：勾选 = 加入手动添加清单；取消勾选 = 从添加清单移除
    const idx = snap.AddVulnArr.indexOf(vulnIde);
    if (target.Checked) {
      if (idx === -1) snap.AddVulnArr.push(vulnIde);
    } else {
      if (idx > -1) snap.AddVulnArr.splice(idx, 1);
    }
  }

  // 历史遗留的「单条勾选通知命令」已删除（2026-11-06 联调发现）：
  // 控制器从未实现该命令（每次勾选都在状态栏刷"命令未找到"噪音），勾选快照实际由
  // vulnSelectionHistory 本地维护、并随 LoadVulnList/批量操作整体上送，删除零风险。
  // （命令名护栏钉死在 tests/ghostCommandGuard.test.ts，防回潮。）
}



function getSelectedParams() {
  const cleanedHistory = JSON.parse(JSON.stringify(vulnSelectionHistory.value));

  const finalHistory = cleanedHistory.filter((snap: any) => {
    if (!snap.Touched) return false;
    if (snap.SelectAll) { snap.AddVulnArr = []; return true; }
    snap.SubVulnArr = [];
    return true; // 不再用内容判断要不要丢弃
  });

  return {
    SelectionHistory: finalHistory.length > 0 ? finalHistory : [{
      SearchKey: "",
      IsScopeTemplateOnly: IsScopeTemplateOnly.value,
      SelectAll: false,
      AddVulnArr: [],
      SubVulnArr: [],
      Touched: false
    }],
    SearchKey: searchText.value,
    TemplateIde: editingTemplate.value.TemplateIde || currentTemplate?.value?.TemplateIde || ''
  };
}


// 一键重置、清空所有多维选择历史，彻底回到初始状态
function resetSelectionAllStatus() {
  vulnSelectionHistory.value = []
  searchText.value = ''
  currentTemplateId.value = ''
  currentTemplate.value = null
  templateModalMode.value = 'add'
  IsScopeTemplateOnly.value = false

  // 重新建立一个干净的初始快照项
  vulnSelectionHistory.value = [{
    SearchKey: '',
    IsScopeTemplateOnly: false,
    SelectAll: false,
    AddVulnArr: [],
    SubVulnArr: [],
    Touched: false
  }]
}



//添加保存模版、编辑保存模版
async function saveTemplateModal(): Promise<void> {
  // 1. 表单基础字段校验
  if (!editingTemplate.value.Name?.trim()) {
    $alert.error(t('common.saveFailed'), t('VulnList.Alert.TemplateNameRequired'))
    return
  }

  //  提取当前被选中的漏洞计算条件 (全选状态、勾选集、排除集)
  const calcCondition = getSelectedParams()

  //  动态判断指令与状态值
  const isAddMode = templateModalMode.value === 'add'
  const activeCommand = isAddMode ? "AddVulnToTemplate" : "EditVulnToTemplate"

  // 如果编辑模式下有特殊字段要求（比如编辑完要解锁，传 false，或者根据你的实际业务调整）
  const editingStatus = isAddMode ? false : false

  const templatePayload = {
    TemplateIde:      editingTemplate.value.TemplateIde || currentTemplate.value?.TemplateIde || '',
    Name:             editingTemplate.value.Name,
    IsFixed:          !!editingTemplate.value.IsFixed,
    VulnType:         editingTemplate.value.VulnType,
    Level:            editingTemplate.value.Level || 'medium',
    Author:           editingTemplate.value.Author || '',
    Description:      editingTemplate.value.Description || '',
    Remark:           editingTemplate.value.Remark || '',
    Reference:        editingTemplate.value.References || '',
    // 传递给后端的漏洞关联核心数据
    VulnTemplateCalc: calcCondition,
    // 🚀 状态标识跟着动态改变
    Editing:          editingStatus
  }

  // 4. 构建发送给 Go 后端的标准 TCP 命令结构
  const result = {
    CommandA: activeCommand, // 🚀 动态使用对应的指令
    Data: templatePayload
  }

  try {
    // 5. 通过 TCP 发送数据到 Go 后端
    await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))

    // 6. 前端 UI 状态本地同步
    if (isAddMode) {
      // 本地列表顶部追加显示新模板
      templates.value.unshift({
        Id: Date.now(),
        ...editingTemplate.value,
        editing: false,
        originalData: {}
      })
    } else {
      // 如果是编辑模式，更新本地列表中对应的模板数据
      const index = templates.value.findIndex(t => t.TemplateIde === templatePayload.TemplateIde)
      if (index > -1) {
        templates.value[index] = { ...templates.value[index], ...editingTemplate.value }
      }
    }

    // 关闭模态框
    showTemplateViewModal.value = false
    refreshChildTemplateList()
    resetSelectionAllStatus()
    // 刷新页面展示
    await LoadVulnList(1, '', '')
  } catch (error) {
    console.error("发送模板数据失败:", error)
    $alert.error(t('VulnList.Alert.SendFailed'), t('VulnList.Alert.BackendError'))
  }
}

//回调子组件中 获取模版列表函数
// 比如在某个刷新按钮或者TCP 回调函数里去调用子组件：
function refreshChildTemplateList() {
  if (templatePanelRef.value) {
    //  语义非常清晰：通过组件引用，调用它暴露的加载函数
    templatePanelRef.value.LoadVulnTemplateList()
  }
}

// ===== 首屏数据自动补拉（2026-10-14，见 CLAUDE.md 3.624）=====
//
// 本组件在 App 里是 **v-show 常驻挂载**，它的 onMounted 早于 App.vue 注册 IPC 接收器
// （子先挂载、父后挂载）；控制器已在运行时（开发环境的常态），回包会在接收器注册前几毫秒
// 到达渲染层并被直接丢弃，而首屏请求只有 onMounted 那一次 ⇒「POC模板列表」与「漏洞模版」
// 首次打开**恒为空**，必须用户手点一次「搜索」重新发请求才出数据（用户报障）。
//
// 这里把「通道已经打通」的三个时机收敛成一个幂等的补拉入口：
//   1) `tcp-listeners-ready` —— App 注册完所有 IPC 接收器之后（App.vue 广播）；
//   2) TCP 连接建立（onStatusChange.connected）—— 覆盖 GUI 先起、控制器后起；
//   3) 控制器回报 `sqlConnSuccess` —— 覆盖"启动时数据库没就绪、之后自动重连成功"。
// **只在列表还是空的时候拉**：既不打断用户翻页/筛选，也不会把「编辑中」的模版状态冲掉。
function ensureFirstScreenData(): void {
  if (vulnerabilities.value.length === 0 && !searchText.value) {
    void LoadVulnList(1, '', '')
  }
  if (templates.value.length === 0) {
    refreshChildTemplateList()
  }
  // 市场对比缓存同样受首屏丢包影响（3.978 同因）：不补拉则漏洞列表「市场状态」列
  // 启动后全「未知」，且 marketLoggedIn 停留在 false。幂等查询，回包覆盖缓存。
  if (Object.keys(marketStatuses.value || {}).length === 0) {
    window.api?.TcpSend('MainGui', 'GetMarketCompareResult', '', '', JSON.stringify({ CommandA: 'GetMarketCompareResult', Data: {} }))
  }
}

// 切子页签时补拉：两个面板同样是 v-show 常驻，只在挂载时拉过一次，之后再没有刷新时机。
// 用户「点开这个页签」本身就是最自然的补拉信号（与手点「搜索」同一条请求）。
watch(activeMainTab, (tab: string) => {
  if (tab === 'template') {
    if (templates.value.length === 0) refreshChildTemplateList()
  } else if (tab === 'list') {
    if (vulnerabilities.value.length === 0 && !searchText.value) void LoadVulnList(1, '', '')
  }
  syncVulnCategoryWithTab(tab)
})

// 2026-10-29：Web 漏洞配置 / 主机漏洞模板两个页签共用同一份 VulnConf。切换页签时若类别
// 不匹配，必须清空表单并切到页签对应的类别——否则会把上一个页签的模板带进来：
// Web 页拿到 host 模板会隐藏测试深度/特权漏洞/置信度/语言，主机页拿到 web 模板会把
// Web 字段一起存进主机模板。清空同时退出编辑态（该模板不属于新页签）。
function syncVulnCategoryWithTab(tab: string): void {
  if (tab === 'config' && (VulnConf.ScanCategory || 'web') === 'host') {
    fillVulnConf(null)
    VulnConf.ScanCategory = 'web'
    endEditVuln()
  } else if (tab === 'hostconfig' && (VulnConf.ScanCategory || 'web') !== 'host') {
    fillVulnConf(null)
    VulnConf.ScanCategory = 'host'
    endEditVuln()
  }
}


// 编辑漏洞（从列表进入配置页面）
function editVulnInline(vuln: any): void {
  selectVuln(vuln)
  // 进入编辑态：页签胶囊标识（保存后由 endEditVuln 清除）
  beginEditVuln(vuln)
  const isGo = vuln?.PocType === 'go'
  const isWasm = vuln?.PocType === 'wasm'
  if (isGo) {
    // 从控制器拉取最新的 Go POC 详情（含源码），保证编辑显示的是磁盘上的最新内容
    const result = { CommandA: 'GetGoPocDetail', Data: { VulnIde: vuln.VulnIde } }
    window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  } else if (isWasm) {
    // WASM 模板：拉取源码文件列表 + 元数据
    const result = { CommandA: 'GetWasmPocDetail', Data: { VulnIde: vuln.VulnIde } }
    window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  }
  // 根据 POC 类型路由：go → Go模板，wasm → WASM模板，host → 主机漏洞模板，其余 → 漏洞配置
  // 2026-10-25 放宽：host 分类即跳主机编辑页（原先还要求 HostProbe 非空——"只设了分类没配探针"
  // 的模板会被误路由到漏洞配置页，用户右键编辑主机模板跳错页即此因；探针可在主机编辑页里补配）
  const isHostTpl = (vuln?.ScanCategory || 'web') === 'host'
  activeMainTab.value = isGo ? 'goconfig' : (isWasm ? 'wasmconfig' : (isHostTpl ? 'hostconfig' : 'config'))
}

// 删除漏洞（单条）：控制器物理删除磁盘 POC + 数据库 + 扫描节点副本，
// 并处理正在扫描的任务（暂停→清理受影响结果→恢复）。前端只负责发指令与提示，
// 只有收到 DeleteVulnResult 才真正从界面移除——避免再次出现"看起来删了、搜索又回来"。
async function deleteVuln(VulnIde: any): Promise<void> {
  const target = (vulnerabilities.value || []).find((v: any) => v.VulnIde === VulnIde)
  const name = target?.Name || VulnIde
  const confirmed = await $alert.confirm(
    t('common.confirmDelete'),
    t('VulnList.Confirm.DeleteVuln', { name }),
    { type: 'error', confirmText: t('common.deleteNow') }
  )
  if (!confirmed) return

  const result = {
    CommandA: 'DeleteVuln',
    Data: { VulnIdes: [VulnIde] }
  }
  $alert.info(t('VulnList.Ctx.DeleteVuln'), t('VulnList.Alert.DeleteVulnSubmitted'), 3000)
  try {
    // 返回 false 表示"连接未就绪，已入队等重连补发"，不代表失败，故不弹错误。
    await window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  } catch (err) {
    console.error('[VulnList] 请求删除漏洞失败:', err)
    $alert.error(t('VulnList.Ctx.DeleteVuln'), t('VulnList.Alert.SendFailed'))
    return
  }
  // 用户确认删除即退出该条的编辑态：删的是正在编辑的那一篇时，胶囊必须立刻消失
  // （最终是否删成功由 DeleteVulnResult 决定；失败时用户可重新打开编辑）。
  endEditVuln(VulnIde)
}

// 批量删除：把当前生效的过滤条件 + 多维勾选快照整体交给控制器解析，
// 全选时是"跨页全部命中项 − 手动取消项"，而不是当前页那 20 条。
async function batchDelete(): Promise<void> {
  const selectAll = isGlobalSelectAll.value
  const explicitIdes = selectAll ? [] : currentSelectedVulnIdes()
  const count = selectAll ? selectedCount.value : explicitIdes.length
  if (count <= 0) {
    $alert.warning(t('VulnList.Ctx.DeleteVuln'), t('VulnList.Alert.DeleteVulnNoSelection'))
    return
  }
  const confirmed = await $alert.confirm(
    t('common.confirmDelete'),
    t('VulnList.Confirm.DeleteVulnBatch', { n: count }),
    { type: 'error', confirmText: t('common.deleteNow') }
  )
  if (!confirmed) return

  const calcCondition = getSelectedParams()
  const result = {
    CommandA: 'DeleteVuln',
    Data: {
      // 全选：VulnIdes 留空，由控制器按下面这些过滤条件解析全量；非全选：只发手动勾选的清单
      VulnIdes: explicitIdes,
      SelectAll: selectAll,
      SearchKey: searchText.value || '',
      // 与 LoadVulnList 同口径：非"仅看模板"范围时强制清空模板 ID，查全局库
      TemplateId: IsScopeTemplateOnly.value ? (currentTemplateId.value || '') : '',
      MarketOnlyUnlisted: marketOnlyUnlisted.value,
      ScanCategory: scanCategoryFilter.value, // 扫描类别（2026-10-24）：全选解析口径与分类视图一致
      FilterPocType: filterPocType.value,     // 过滤开关（2026-11-05）：全选解析口径与「过滤开关」视图一致
      FilterTestDepth: filterTestDepth.value,
      FilterPrivilege: filterPrivilege.value,
      FilterEnabled: filterEnabled.value,
      SelectionHistory: calcCondition.SelectionHistory
    }
  }
  $alert.info(t('VulnList.Ctx.DeleteVuln'), t('VulnList.Alert.DeleteVulnSubmitted'), 3000)
  try {
    // 返回 false 表示"连接未就绪，已入队等重连补发"，不代表失败，故不弹错误。
    await window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  } catch (err) {
    console.error('[VulnList] 请求批量删除漏洞失败:', err)
    $alert.error(t('VulnList.Ctx.DeleteVuln'), t('VulnList.Alert.SendFailed'))
  }
}

// 批量启停：翻转勾选 POC 的 Enabled（2026-11-06 补实现——此前 GUI 发出的 BatchToggleStatus
// 命令控制器没有处理器，按钮点了静默无效）。与批量删除同款全选口径：控制器按当前生效
// 过滤规则（搜索词/模板范围/仅未上架/扫描类别/「过滤开关」）解析跨页全量，保证"所见=所得"；
// 控制器逐条走 AddVuln 权威链路（yaml/go/wasm-meta 落盘 + DB + 内存池 + 全节点广播），
// 完成后回 BatchToggleStatusResult（异步：全选数千条时受理即返回）。
async function batchToggleStatus(): Promise<void> {
  const selectAll = isGlobalSelectAll.value
  const explicitIdes = selectAll ? [] : currentSelectedVulnIdes()
  const count = selectAll ? selectedCount.value : explicitIdes.length
  if (count <= 0) {
    $alert.warning(t('common.batchToggleStatus'), t('VulnList.Alert.BatchToggleNoSelection'))
    return
  }
  const confirmed = await $alert.confirm(
    t('common.batchToggleStatus'),
    t('VulnList.Confirm.BatchToggle', { n: count }),
    { type: 'warning' }
  )
  if (!confirmed) return

  const calcCondition = getSelectedParams()
  const result = {
    CommandA: 'BatchToggleStatus',
    Data: {
      // 全选：VulnIdes 留空，由控制器按下面这些过滤条件解析全量；非全选：只发手动勾选的清单
      VulnIdes: explicitIdes,
      SelectAll: selectAll,
      SearchKey: searchText.value || '',
      // 与 LoadVulnList 同口径：非"仅看模板"范围时强制清空模板 ID，查全局库
      TemplateId: IsScopeTemplateOnly.value ? (currentTemplateId.value || '') : '',
      MarketOnlyUnlisted: marketOnlyUnlisted.value,
      ScanCategory: scanCategoryFilter.value, // 扫描类别（2026-10-24）：全选解析口径与分类视图一致
      FilterPocType: filterPocType.value,     // 过滤开关（2026-11-05）：全选解析口径与「过滤开关」视图一致
      FilterTestDepth: filterTestDepth.value,
      FilterPrivilege: filterPrivilege.value,
      FilterEnabled: filterEnabled.value,
      SelectionHistory: calcCondition.SelectionHistory
    }
  }
  $alert.info(t('common.batchToggleStatus'), t('VulnList.Alert.BatchToggleSubmitted'))
  try {
    await window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  } catch (err) {
    console.error('[VulnList] 请求批量启停失败:', err)
    $alert.error(t('common.batchToggleStatus'), t('VulnList.Alert.SendFailed'))
  }
}

// 批量签名 WASM：非全选时收集当前页勾选的 WASM 漏洞 UUID；全选（2026-11-06）与批量删除/
// 启停/分享同款口径——VulnIdes 留空 + 过滤条件交控制器解析跨页全量，非 WASM 由控制器
// 静默跳过（不计失败）。文案走语言包（原先两处硬编码中文，四端语言包规则违规）。
function batchSignWasm(): void {
  const selectAll = isGlobalSelectAll.value
  const checked = vulnerabilities.value || []
  const wasmUuids = selectAll ? [] : checked
    .filter((v: any) => v.Checked && (v.PocType || '') === 'wasm' && v.VulnIde)
    .map((v: any) => v.VulnIde)
  const skipped = selectAll ? 0 : checked.filter((v: any) => v.Checked && (v.PocType || '') !== 'wasm').length
  if (selectAll ? selectedCount.value <= 0 : !wasmUuids.length) {
    $alert.warning(t('VulnList.Action.BatchSign'), skipped ? t('VulnList.Alert.BatchSignNoWasm', { n: skipped }) : t('VulnList.Alert.SelectWasmToSign'))
    return
  }
  const calcCondition = getSelectedParams()
  const result = {
    CommandA: 'WasmBatchSign',
    Data: selectAll ? {
      // 全选：uuids 留空，由控制器按下面这些过滤条件解析跨页全量（非 WASM 自动跳过）
      SelectAll: selectAll,
      SearchKey: searchText.value || '',
      TemplateId: IsScopeTemplateOnly.value ? (currentTemplateId.value || '') : '',
      MarketOnlyUnlisted: marketOnlyUnlisted.value,
      ScanCategory: scanCategoryFilter.value, // 扫描类别（2026-10-24）：全选解析口径与分类视图一致
      FilterPocType: filterPocType.value,     // 过滤开关（2026-11-05）：全选解析口径与「过滤开关」视图一致
      FilterTestDepth: filterTestDepth.value,
      FilterPrivilege: filterPrivilege.value,
      FilterEnabled: filterEnabled.value,
      SelectionHistory: calcCondition.SelectionHistory
    } : { uuids: wasmUuids }
  }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  const msg = selectAll
    ? t('VulnList.Alert.BatchSignSubmittedAll')
    : t('VulnList.Alert.BatchSignSubmitted', { n: wasmUuids.length })
  $alert.info(t('VulnList.Action.BatchSign'), skipped ? msg + t('VulnList.Alert.BatchSignSkippedSuffix', { n: skipped }) : msg)
}

// ===== POC 市场 =====

// 应用市场对比结果：status 为 published(已上架)/none(未上架)/unknown(未比对)
function applyMarketResults(results: any[]): void {
  const map: Record<string, any> = {}
  for (const r of results || []) {
    if (r && r.vulnIde) map[r.vulnIde] = r
  }
  marketStatuses.value = map
}

// 刷新市场对比：通知控制器拉取市场哈希清单并与本地 POC 比对
function refreshMarketCompare(): void {
  const result = { CommandA: 'SyncMarketHashes', Data: {} }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

// 当前勾选的 POC 列表（全选模式 = 全部减取消项）
function currentSelectedVulnIdes(): string[] {
  if (isGlobalSelectAll.value) {
    const sub = new Set(subVulnArr.value || [])
    return (vulnerabilities.value || []).map((v: any) => v.VulnIde).filter((id: string) => !sub.has(id))
  }
  return [...(addVulnArr.value || [])]
}

// 分享到市场：直接提交（控制器用登录 token 或本地激活码认证）；
// 需要登录时（激活码无效/过期）由 SharePocToMarketResult 唤起用户中心，网络错误不弹登录。
// 分享到市场：vip=0 分享为免费 POC（5 积分），vip=1 分享为 VIP POC（10 积分）；
// 审核通过后积分自动到账（绑定用户，后台可配置），用户侧只展示通用提示。
//
// 【勾选口径】全选时**不再由前端拼"当前页 20 条"**，而是把当前生效的过滤条件（搜索词 /
// 模板范围 / 仅显示未上架）连同多维勾选快照一起交回控制器解析——控制器用与列表分页**同一份**
// 解析管线（ResolveSelectedVulnIdes）算出"生效过滤规则命中的全部 POC（跨页）− 手动取消项"。
// 例：未搜任何关键字 + 全选 ⇒ 分享整个漏洞库（而非当前页）；搜了 weblogic + 全选 ⇒ 只分享
// 命中的 weblogic 系列。非全选时仍只分享用户手动勾选的那几条（vulnIdes）。
function shareToMarket(vip = 0): void {
  const selectAll = isGlobalSelectAll.value
  const ides = selectAll ? [] : currentSelectedVulnIdes()
  if (!selectAll && !ides.length) {
    $alert.warning(t('VulnList.Action.ShareToMarket'), t('VulnList.Alert.SelectPocToShare'))
    return
  }
  const calcCondition = getSelectedParams()
  const result = {
    CommandA: 'SharePocToMarket',
    Data: {
      // 全选：vulnIdes 留空，由控制器按下面这些过滤条件解析全量；非全选：只发手动勾选的清单
      vulnIdes: ides,
      SelectAll: selectAll,
      SearchKey: searchText.value || '',
      // 与 LoadVulnList 同口径：非"仅看模板"范围时强制清空模板 ID，查全局库
      TemplateId: IsScopeTemplateOnly.value ? (currentTemplateId.value || '') : '',
      MarketOnlyUnlisted: marketOnlyUnlisted.value,
      ScanCategory: scanCategoryFilter.value, // 扫描类别（2026-10-24）：全选解析口径与分类视图一致
      FilterPocType: filterPocType.value,     // 过滤开关（2026-11-05）：全选解析口径与「过滤开关」视图一致
      FilterTestDepth: filterTestDepth.value,
      FilterPrivilege: filterPrivilege.value,
      FilterEnabled: filterEnabled.value,
      SelectionHistory: calcCondition.SelectionHistory,
      vip
    }
  }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  pendingShareVip.value = vip
  // 这里只提示"已发出请求"：真正的成功/失败以后端 SharePocToMarketResult 为准。
  // 旧实现点击后立即弹「已提交全部 POC」，而全选分享可能有几千条、控制器还在逐条提交，
  // 甚至随后就因登录失效中断——用户看到的却是"已全部成功"。
  $alert.info(
    t('VulnList.Action.ShareToMarket'),
    selectAll ? t('VulnList.Alert.ShareSubmittingAll') : t('VulnList.Alert.ShareSubmittingCount', { n: ides.length })
  )
}

// ===== 右键菜单：POC 市场操作 =====

// 右键：全部漏洞对比POC商店（复用刷新市场对比：拉市场哈希清单并与本地全部 POC 比对）
function ctxCompareMarket(): void {
  closeVulnContextMenu()
  refreshMarketCompare()
}

// 仅显示未上架POC：切换过滤开关，开启/关闭后重新请求本地漏洞列表。
// 过滤在控制器实现（GetVulnPageList 分页前按市场对比结果 status=none 过滤）。
function toggleMarketOnlyUnlisted(): void {
  closeVulnContextMenu()
  marketOnlyUnlisted.value = !marketOnlyUnlisted.value
  currentPage.value = 1
  LoadVulnList(1, searchText.value, currentTemplateId.value)
}

// 右键：批量分享到POC商店（复用勾选分享，一次提交多个 POC 到待审核）
// 右键二级菜单：分享为免费POC / 分享为VIP POC
function ctxShareToMarket(vip = 0): void {
  closeVulnContextMenu()
  shareToMarket(vip)
}

// POC商店下载完成回调：刷新本地漏洞列表 + 市场对比，让新下载的 POC 立即出现在列表
function onPocStoreDownloaded(): void {
  LoadVulnList(currentPage.value, searchText.value, currentTemplateId.value)
  refreshMarketCompare()
}

// ===== 字段过滤 =====
function openFilterModal(): void { tempSelectedFields.value = [...selectedFields.value]; showFilterModal.value = true }
function applyFieldFilter(): void { selectedFields.value = [...tempSelectedFields.value]; saveSelectedFields(selectedFields.value); showFilterModal.value = false }
function resetFieldFilter(): void { tempSelectedFields.value = [...defaultSelectedFields]; selectedFields.value = [...defaultSelectedFields]; saveSelectedFields(selectedFields.value); showFilterModal.value = false }

// ===== 右键菜单 =====
// 二级子菜单最小宽度（与 VulnList.css 的 .vuln-list-ctx-submenu-panel min-width 保持一致）
const CTX_SUBMENU_MIN_WIDTH = 230
const CTX_VIEWPORT_MARGIN = 8

// 右键菜单定位（2026-11-06 增强视口自适应）：渲染后实测菜单矩形——
// ① 底部溢出 → 整体上移（「过滤开关」子菜单拉长主菜单后，低处右键更易溢出）；
// ② 右侧溢出 → 整体左移；
// ③ 右侧放不下一个二级子菜单（left:100% 朝右展开会溢出窗口外点不到）且左侧放得下
//    → 加 flipSub 类，CSS 把子菜单改为朝左展开（right:100%）。
// 修复「批量分享到POC商店」「过滤开关」两个子菜单在屏幕右缘被裁剪的既有缺陷。
function showVulnContextMenu(event: any, vuln: any): void {
  vulnContextMenu.value = { show: true, x: event.clientX, y: event.clientY, vuln, flipSub: false }
  void nextTick().then(() => {
    const el = vulnCtxMenuEl.value
    if (!el || !vulnContextMenu.value.show) return
    // clamp 逻辑抽成函数并**自适应收敛**：首渲后字体/图标就位会逐步改变菜单尺寸
    // （实测 373→384→393px 渐进），单次/固定二次 clamp 都可能残留溢出——
    // 循环校准直到菜单完全入窗（最多 3 次，60ms 间隔）（2026-11-06 联调实测发现）。
    let tries = 0
    const applyOnce = (): boolean => {
      if (!vulnContextMenu.value.show || !el.isConnected) return true
      const rect = el.getBoundingClientRect()
      if (rect.bottom > window.innerHeight - CTX_VIEWPORT_MARGIN) {
        vulnContextMenu.value.y = Math.max(CTX_VIEWPORT_MARGIN, window.innerHeight - rect.height - CTX_VIEWPORT_MARGIN)
      }
      const fitsRight = rect.right + CTX_SUBMENU_MIN_WIDTH + CTX_VIEWPORT_MARGIN <= window.innerWidth
      if (!fitsRight) {
        const fitsLeft = vulnContextMenu.value.x - CTX_SUBMENU_MIN_WIDTH - CTX_VIEWPORT_MARGIN >= CTX_VIEWPORT_MARGIN
        if (fitsLeft) vulnContextMenu.value.flipSub = true
        if (rect.right > window.innerWidth - CTX_VIEWPORT_MARGIN) {
          vulnContextMenu.value.x = Math.max(CTX_VIEWPORT_MARGIN, window.innerWidth - rect.width - CTX_VIEWPORT_MARGIN)
        }
      }
      const after = el.getBoundingClientRect()
      return after.bottom <= window.innerHeight - 2 && after.right <= window.innerWidth - 2
    }
    applyOnce()
    const runCalib = (): void => {
      if (!vulnContextMenu.value.show) return
      if (applyOnce() || ++tries >= 3) return
      window.setTimeout(runCalib, 60)
    }
    window.setTimeout(runCalib, 60)
  })
}
function closeVulnContextMenu(): void { vulnContextMenu.value.show = false }

// 右键菜单关闭修复（2026-11-05）：此前只靠 document 的 click **冒泡**关闭，而漏洞行内大部分
// 单元格（勾选框/ID/类型/漏洞ID/签名/市场/操作列）都加了 @click.stop——点击列表时事件根本
// 到不了 document，菜单残留不消失（真实缺陷）。
// 修复：注册**捕获阶段**的全局 mousedown/click/contextmenu 关闭钩子，捕获先于任何 .stop
// 处理器执行；目标落在菜单内（含二级子菜单）则交给菜单项自身的关闭逻辑，不误关。
const vulnCtxMenuEl = ref<HTMLElement | null>(null)
function handleGlobalCtxClose(e: any): void {
  const el = vulnCtxMenuEl.value
  if (el && e.target instanceof Node && el.contains(e.target)) return
  closeVulnContextMenu()
}

// 右键菜单「全选/取消全选」项：toggleSelectAll 本体不关菜单（列表工具栏共用），菜单里包一层
function ctxToggleSelectAll(): void {
  toggleSelectAll()
  closeVulnContextMenu()
}

// 插件右键菜单扩展点（vulnList）：当前漏洞与勾选集合作为上下文下发给插件
const { pluginItems, onPluginItemClick } = usePluginContextMenu('vulnList')
function onPluginMenuClick(pi: any): void {
  onPluginItemClick(pi, {
    vulnIde: vulnContextMenu.value.vuln?.VulnIde,
    vulnName: vulnContextMenu.value.vuln?.VulnName,
    selectedIds: currentSelectedVulnIdes(),
  })
  closeVulnContextMenu()
}
function ctxEditVuln(): void { if (vulnContextMenu.value.vuln) editVulnInline(vulnContextMenu.value.vuln); closeVulnContextMenu() }
function ctxDeleteVuln(): void { if (vulnContextMenu.value.vuln) deleteVuln(vulnContextMenu.value.vuln.VulnIde); closeVulnContextMenu() }

// ===== 配置操作 =====
function addVuln(category = 'web'): void {
  selectedVuln.value = null
  fillVulnConf(null)
  // 扫描类别由入口页面决定（2026-10-26，3.821）：主机漏洞模板页新增=host、漏洞配置页新增=web，
  // 编辑器已移除类别切换——手动切换会让模板携带错误形态字段（主机模板带 HostProbe 却按 Web POC 扫描）
  VulnConf.ScanCategory = category
  // 新增 ≠ 编辑：显式退出编辑态，否则胶囊会挂在"新增"的表单上误导用户
  endEditVuln()
  // 新增进入对应配置页（主机→主机漏洞模板页，其余→yaml 漏洞配置）；用户可在 Go模板 标签页切换类型
  activeMainTab.value = category === 'host' ? 'hostconfig' : 'config'
}

function clearConfig(): void {
  fillVulnConf(null)
  // 清空表单 = 放弃本次编辑，胶囊同步消失
  endEditVuln()
}
function pocValidation(): void {}
function saveDefaultConfig(): void {}
function loadDefaultConfig(): void {}
//编辑漏洞
async function editVuln(): Promise<void> {
  // reactive 转普通对象
  console.log('saveVuln==============()')
  // 扫描类别兜底（2026-10-26，3.821）：在主机漏洞模板页更新的一律保持 host（同 saveVuln）
  if (activeMainTab.value === 'hostconfig') VulnConf.ScanCategory = 'host'
  const snapshot: any = JSON.parse(JSON.stringify(VulnConf))
  console.log("snapshot保存漏洞>>:", snapshot)
  // 是否新增
  const isAdd = !snapshot.VulnIde
  const result: any = {
    CommandA: isAdd ? "AddVuln" : "UpdateVuln",
    VulnIde: snapshot.VulnIde,
    Data: snapshot,
  }
  const jsonStr: string = JSON.stringify(result)
  // 发送到 Go（TcpSend 发送成功返回 true，见 electron/preload.ts）
  const sendOk = await window.api?.TcpSend("MainGui", result.CommandA, "", "", jsonStr) === true
  if (sendOk !== true) {
    // 2026-12-14 用户报障：修改/添加漏洞无任何提示，用户以为没保存成功 —— 失败必须弹窗
    $alert.error(t('VulnCfg.Action.UpdateVuln'), t('VulnList.Alert.VulnSaveFailed'))
    return
  }
  // 前端本地列表同步
  if (!isAdd) {
    // 修改
    const idx = vulnerabilities.value.findIndex(
        v => v.VulnIde === snapshot.VulnIde
    )

    if (idx !== -1) {
      vulnerabilities.value[idx] = snapshot
    }
    selectedVuln.value = snapshot
  } else {
    // 新增
    snapshot.Id = (currentPage.value - 1) * pageSize.value + vulnerabilities.value.length + 1
    vulnerabilities.value.push(snapshot)
    selectedVuln.value = vulnerabilities.value[vulnerabilities.value.length - 1]
  }
  // 保存成功（已下发 AddVuln / UpdateVuln）⇒ 退出编辑态，页签胶囊消失
  endEditVuln()
  $alert.success(t('VulnCfg.Action.UpdateVuln'), t('VulnList.Alert.VulnUpdateSaved'))
}

async function saveVuln(): Promise<void> {
  // reactive 转普通对象
  console.log('saveVuln==============()')
  VulnConf.VulnIde ="";
  VulnConf.Id =0;
  // 扫描类别兜底（2026-10-26，3.821）：在主机漏洞模板页保存的一律是 host 模板——
  // 编辑器已移除类别切换，这里防"编辑中途切到别的页签再保存"把 host 模板存成 web
  if (activeMainTab.value === 'hostconfig') VulnConf.ScanCategory = 'host'
  const snapshot: any = JSON.parse(JSON.stringify(VulnConf))
  console.log("snapshot保存漏洞>>:", snapshot)

  const result: any = {
    CommandA:"AddVuln",
    VulnIde: snapshot.VulnIde,
    Data: snapshot,
  }
  const jsonStr: string = JSON.stringify(result)
  // 发送到 Go（TcpSend 发送成功返回 true，见 electron/preload.ts）
  const sendOk = await window.api?.TcpSend("MainGui", result.CommandA, "", "", jsonStr) === true
  if (sendOk !== true) {
    // 2026-12-14 用户报障：添加/修改漏洞无任何提示，用户以为没保存成功 —— 失败必须弹窗
    $alert.error(t('VulnWasm.Action.AddSaveVuln'), t('VulnList.Alert.VulnSaveFailed'))
    return
  }
  // 前端本地列表同步
    snapshot.Id =  (currentPage.value - 1) * pageSize.value + vulnerabilities.value.length + 1
    vulnerabilities.value.push(snapshot)
    selectedVuln.value = vulnerabilities.value[vulnerabilities.value.length - 1]
  // 保存成功（漏洞配置 / Go模板 / WASM模板 三个页签共用这个保存入口）⇒ 退出编辑态，胶囊消失
  endEditVuln()
  $alert.success(t('VulnWasm.Action.AddSaveVuln'), t('VulnList.Alert.VulnAddSaved'))
}

function runTest(): void {
  VulnConf.TestConfig.ResponseData = 'HTTP/1.1 200 OK\nContent-Type: text/html\n\n<html>测试响应</html>'
}
function clearTestData(): void {
  VulnConf.TestConfig.RequestData  = ''
  VulnConf.TestConfig.ResponseData = ''
}
function saveTestConfig(): void {}

// ===== 模板操作 =====
//editMode 是否为编辑模式 true=编辑模式 false=添加模式
function openAddTemplateModal(isEditMode:boolean): void {
  if (isEditMode === true){
    showTemplateViewModal.value = true
  }else{
    templateModalMode.value = 'add'
    editingTemplate.value = { Name: '', VulnType: 'web', Level: 'medium', Description: '' }
    currentTemplate.value = null
    selectedTemplateVulns.value = []
    templateVulnSearchText.value = ''
    tplVulnPage.value = 1
    showTemplateViewModal.value = true
  }

}
// 退出编辑模式
function exitTemplateEditMode() {
  vulnSelectionHistory.value = [] // 彻底清空，避免残留快照串场
//  关闭漏洞列表顶部的警示条状态（你原本应该有这一行）

  //遍历你的 templates 列表，强行将所有卡片的 Editing 状态洗回 false
  if (templates.value && templates.value.length > 0) {
    templates.value.forEach(item => {
      item.Editing = false
    })
  }

  // 把父组件记录当前选中的 ID 和模板全部置空
  currentViewingIde.value=''
  currentTemplateId.value = ''
  currentTemplate.value = null

  currentTemplateId.value = ''
  currentTemplate.value = null
  templateModalMode.value = 'add'
  IsScopeTemplateOnly.value = false
  isGlobalSelectAll.value = false
  searchText.value = ''

  vulnSelectionHistory.value = [{
    SearchKey: '',
    IsScopeTemplateOnly: false,
    SelectAll: false,
    AddVulnArr: [],
    SubVulnArr: [],
    Touched: false
  }]

  LoadVulnList(1, '', '')
}

// 监听勾选框变化，根据状态刷新列表
watch(IsScopeTemplateOnly, (newVal) => {
  console.log("漏洞范围发生切换，当前是否仅看模板:", newVal)
  // 1. 重置页码到第 1 页
  currentPage.value = 1
  // 2. 核心逻辑判断：
  // 如果勾选了“仅看当前模板范围”(true)，则把当前的 currentTemplateId 传过去过滤
  // 如果取消勾选(false)，代表要看全局漏洞库，则传入空字符串 "" 告诉后端不限制模板
  const targetTemplateId = newVal ? currentTemplateId.value : ""
  // 3. 立即调用后端接口刷新列表
  LoadVulnList(1, searchText.value, targetTemplateId)
})

//  统一处理右键菜单中模板相关的点击行为
async function handleTemplateAction() {
  closeVulnContextMenu()
  console.log('handleTemplateAction==============',templateModalMode.value)
  // 1. 如果当前没有处于任何模板上下文（纯粹在漏洞列表里右键）
  if (templateModalMode.value === 'add') {
    await addToTemplateInit(currentTemplateId.value)
    return
  }


  // 2. 如果当前处于“编辑”或“查看”模板模式
  if (templateModalMode.value === 'edit' || templateModalMode.value === 'view') {
    // 💡 核心：把当前正在编辑/查看的模板数据，塞进回显的表单变量中
    if (currentTemplate.value) {
      // 如果你之前是用 editingTemplate.value 来绑定模态框表单：
      editingTemplate.value = { ...currentTemplate.value }
      // 保证 References 这类多行文本的换行符能正常显示（如果是数组则转成字符串）
      if (Array.isArray(editingTemplate.value.References)) {
        editingTemplate.value.References = editingTemplate.value.References.join('\n')
      }
    }

    // 打开模态框（此时 templateModalMode 的状态会直接传给模态框，控制里面的 readonly 属性）
    showTemplateViewModal.value = true
    // 【把异步计算通知放到最后，并加入 try...catch 保护机制】
    try {
      // 即使不需要拦截，也通过传参把当前真实的 ID 送过去，防止空指针
      await EditVulnToTemplateInit(currentTemplateId.value || "")
    } catch (err) {
      console.error("后台计算漏洞选中数量时发生异常，但不影响弹窗展示:", err)
    }
  }
}
function editTemplate(template: any): void {
  console.log("编辑漏洞模版啦", template);
  AddVulnTemplateMsg.value = "当前正在编辑漏洞模版[" + template.Name + "]"
  template.editing = true;
  currentTemplateId.value = template.TemplateIde || ''
  currentTemplate.value = template
  templateModalMode.value = 'edit'

  // 进入编辑时，通常清除查看状态
  currentViewingIde.value = '';

  // 遍历列表，将当前点击的模板 Editing 设为 true，其余设为 false
  templates.value.forEach(item => {
    item.Editing = (item.TemplateIde === template.TemplateIde);
  });

  // 从后端结构中解出历史快照数组并还原给前端容器
// 在 editTemplate 和 viewTemplate 中还原数据时：
  if (template.VulnTemplateCalc?.SelectionHistory) {
    vulnSelectionHistory.value = template.VulnTemplateCalc.SelectionHistory.map((snap: any) => ({
      SearchKey: snap.SearchKey || "",
      IsScopeTemplateOnly: snap.IsScopeTemplateOnly ?? !!template.VulnTemplateCalc?.IsScopeTemplateOnly ?? true,
      SelectAll: !!snap.SelectAll,
      AddVulnArr: snap.AddVulnArr ? [...snap.AddVulnArr] : [],
      SubVulnArr: snap.SubVulnArr ? [...snap.SubVulnArr] : [],
      Touched: true // 来自后端的已保存规则，必须视为有效
    }))

  } else {
    // 彻底的老格式兜底
    vulnSelectionHistory.value = [{
      SearchKey:           template.VulnTemplateCalc?.SearchKey || '',
      IsScopeTemplateOnly: template.VulnTemplateCalc?.IsScopeTemplateOnly ?? true,
      SelectAll:           !!template.VulnTemplateCalc?.SelectAll,
      Touched: true, // 来自后端的已保存规则，必须视为有效
      AddVulnArr:          template.VulnTemplateCalc?.AddVulnArr ? [...template.VulnTemplateCalc.AddVulnArr] : [],
      SubVulnArr:          template.VulnTemplateCalc?.SubVulnArr ? [...template.VulnTemplateCalc.SubVulnArr] : []
    }]
  }

  editingTemplate.value = { ...template }
  searchText.value = template.VulnTemplateCalc?.SearchKey || ''
  IsScopeTemplateOnly.value = true
  activeMainTab.value = 'list'
  LoadVulnList(1, searchText.value, currentTemplateId.value)
}


function saveTemplate(template: any): void {
  // 发送数据给后端成功后的回调里，解除编辑状态：
  templates.value.forEach(item => {
    item.Editing = false;
  });
  template.editing = false;
  template.originalData = {}
}
function cancelEditTemplate(template: any): void {
  // 将所有模板的编辑状态解除
  templates.value.forEach(item => {
    item.Editing = false;
  });
  if (template.originalData.Name) { Object.assign(template, template.originalData) }
  else { templates.value = templates.value.filter(t => t.Id !== template.Id) }
  template.editing = false; template.originalData = {}
}

//删除漏洞模版
async function deleteTemplate(TemplateIde: any,Name: string): Promise<void> {
  const confirmed = await $alert.confirm(t('common.confirmDelete'), '确定要删除['+Name+']此漏洞模板吗？', { type: 'error', confirmText: t('common.deleteNow') })

  if (confirmed) {
    const result = {
      CommandA: "delVulnTemplate",
      Data: {
        Name: Name,
        TemplateIde: TemplateIde,
      }
    }

    const delOk = await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
    if (delOk ===true){
      templates.value = templates.value.filter(
          t => t.TemplateIde !== TemplateIde
      )
      //刷新模版列表
      refreshChildTemplateList()
    }else{
      $alert.error("Error",t('VulnList.Alert.DeleteTemplateFailed'))
    }

  }
}

// 右键菜单：清除所有勾选状态
function ctxClearAllSelection(): void {
  console.log("清空前端多维勾选历史...");

  // 1. 一键清空所有历史快照
  vulnSelectionHistory.value = [];

  // 2. 重新初始化一个完全干净的全局空白未全选快照
  resetSelectionAllStatus();

  // 3. 原地重刷当前页的 Checkbox
  vulnerabilities.value = vulnerabilities.value.map(v => {
    v.Checked = false; // 既然全部清空了，当前页全部强制为 false
    return v;
  });

  closeVulnContextMenu();
  $alert.success(t('common.opSuccess'), t('VulnList.Alert.ClearedChecked'));
}
//查看漏洞模版
// 触发查看模板时，必须完整克隆或赋值对象
function viewTemplate(template: any): void {
  AddVulnTemplateMsg.value = "当前正在查看漏洞模版[" + template.Name + "]"
  currentTemplateId.value = template.TemplateIde || ''
  currentTemplate.value = template
  templateModalMode.value = 'view'
  currentViewingIde.value = template.TemplateIde;

  templates.value.forEach(item => {
    item.Editing = false;
  });

  if (template.VulnTemplateCalc?.SelectionHistory) {
    // ⚠️ 逐层**归一化数组字段**（2026-10-19，见 CLAUDE.md 3.686）：
    //    控制器下发的规则层里 AddVulnArr/SubVulnArr 可能是 `null`（内置种子模版历史上留的是
    //    nil 切片）。原样塞进状态后，渲染/交互里对它们取 .length、.indexOf、.filter
    //    会在**渲染期或点击时**抛 TypeError —— 表现就是「查看」报错、面板空白。
    //    这里与 editTemplate（下方同款 map）保持同一口径，脏数据一律补成空数组。
    vulnSelectionHistory.value = template.VulnTemplateCalc.SelectionHistory.map((snap: any) => ({
      SearchKey:           snap.SearchKey || "",
      // 与 editTemplate 同款回退链（层自身 → 模版级 → true），两条路径保持同一口径
      IsScopeTemplateOnly: snap.IsScopeTemplateOnly ?? !!template.VulnTemplateCalc?.IsScopeTemplateOnly ?? true,
      SelectAll:           !!snap.SelectAll,
      AddVulnArr:          snap.AddVulnArr ? [...snap.AddVulnArr] : [],
      SubVulnArr:          snap.SubVulnArr ? [...snap.SubVulnArr] : [],
      // 查看态不带 Touched：保持原有语义（只有"生效中"的规则层才在面板上出芯片）
      Touched:             !!snap.Touched,
    }))
  } else {
    vulnSelectionHistory.value = [{
      SearchKey: template.VulnTemplateCalc?.SearchKey || '',
      IsScopeTemplateOnly: template.VulnTemplateCalc?.IsScopeTemplateOnly ?? true, // 补齐这行
      SelectAll: !!template.VulnTemplateCalc?.SelectAll,
      AddVulnArr: template.VulnTemplateCalc?.AddVulnArr ? [...template.VulnTemplateCalc.AddVulnArr] : [],
      SubVulnArr: template.VulnTemplateCalc?.SubVulnArr ? [...template.VulnTemplateCalc.SubVulnArr] : [],
      Touched: false
    }]
  }

  editingTemplate.value = { ...template }
  searchText.value = template.VulnTemplateCalc?.SearchKey || ''

  IsScopeTemplateOnly.value = true
  activeMainTab.value = 'list'

  LoadVulnList(1, searchText.value, currentTemplateId.value)
}

//获取漏洞列表
function GetVulnList(msgData: any) {
  currentPage.value = msgData.page || 1

  vulnerabilities.value = (msgData.data || []).map(
      (item: any, index: number) => {
        return {
          ...item,
          Id: (msgData.page - 1) * msgData.pageSize + index + 1,
          Checked: !!item.Checked
        }
      }
  )

  // 🚀 删除原来这一整段：
  // if (vulnerabilities.value.length === 0) {
  //   isGlobalSelectAll.value = false
  // } else {
  //   isGlobalSelectAll.value = vulnerabilities.value.every(v => v.Checked)
  // }
  // 头部勾选框该显示什么状态，完全交给只读的 isAllSelected 计算属性去算，
  // 绝不能让“本页是否凑巧全勾”这种视觉巧合反向篡改 SelectAll 这个模型语义字段。

  pageSize.value = msgData.pageSize || 20
  totalVuln.value = msgData.total || 0
  totalPages.value = msgData.totalPage || 1

  // 消费"编辑漏洞模版"跳转（见 pendingEditVuln 注释）：按 VulnIde 找到那一行 → 进编辑态。
  // 找不到（模版已被删除 / 该 id 不在漏洞库）时明确告知，而不是让用户看着一个"跳过来了但没反应"的列表。
  const pending = pendingEditVuln.value
  if (pending) {
    pendingEditVuln.value = null
    const row = vulnerabilities.value.find((v: any) => String(v?.VulnIde || '') === pending.ide)
        || (pending.name ? vulnerabilities.value.find((v: any) => String(v?.Name || '') === pending.name) : undefined)
    if (row) {
      editVulnInline(row)
    } else {
      $alert.warning(t('VulnList.Jump.EditNotFoundTitle'),
          t('VulnList.Jump.EditNotFound', { key: pending.ide || pending.name }))
    }
  }
}


// 控制器发送漏洞模版列表，获取漏洞模版列表
function TCPGetVulnTemplateList(msgData: any) {
  // 兜底校验，确保一定是数组，如果不是则给个空数组 []
  const rawList = Array.isArray(msgData?.data) ? msgData.data : [];

  // 清洗数据，防止关键的主键字段缺失或重复
  const seenIdes = new Set<string>();

  templates.value = rawList
      .map((tpl: any, index: number) => {
        // 如果后端没给 TemplateIde，前端强行用 index 缝合一个，绝对不能让它为 null 或空字符串
        let finalIde = tpl.TemplateIde || tpl.id || `tpl-fallback-${index}`;

        // 如果发现后端给的 Ide 竟然在列表里重复了，强行加后缀去重，保护 Vue 的 key 渲染
        if (seenIdes.has(finalIde)) {
          finalIde = `${finalIde}-dup-${index}`;
        }
        seenIdes.add(finalIde);

        // 返回干净、规范的对象
        return {
          ...tpl,
          TemplateIde: finalIde,
          Name: tpl.Name || t('VulnList.Default.UnnamedTemplate'),
          References: tpl.Reference || tpl.References || '', // 兼容后端可能写错的单复数
          VulnTemplateCalc: tpl.VulnTemplateCalc || { SearchKey: "" } // 确保子属性不为 null
        };
      });

  console.log("漏洞模板列表加载/刷新成功，安全处理后的数量：", templates.value.length);
}

// ===== TCP =====
function vuln_list_TcpOnReceiveGoData(): void {
  unsubscribeTcp = tcpBus.on('vuln_list', (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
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

     /* if (commStr2 === "AddVuln"){//添加漏洞返回
        console.log('添加漏洞控制器返回 >>', msg.Data)
      }*/


      switch (msg.CommandA) {
        case 'sqlConnSuccess': {//控制器回报数据库就绪（首连 / 自动重连成功）→ 补拉首屏数据
          // 启动时数据库未就绪的话，首屏请求会被控制器回成"仅弹一条错误提示"，
          // 之后没有任何重发时机 —— 这里就是那个时机（见 ensureFirstScreenData 注释）。
          ensureFirstScreenData()
          break
        }
        case 'PocLanguageList': {//POC 多语言语言清单（2026-09-27 单文件多语言）
          const langs = msg.Data?.Languages
          if (Array.isArray(langs) && langs.length > 0) {
            pocLanguages.value = langs.filter((x: any) => typeof x === 'string' && x)
          }
          break
        }
        case 'VulnListData': {//收到漏洞列表数据
          if (!msg.Data || !Array.isArray(msg.Data.data)) {
            console.warn('[VulnListData] 漏洞列表数据格式错误:', msg.Data)
            break
          }

          GetVulnList(msg.Data)
          break
        }case 'AddVulnToTemplateInit':{//收到添加漏洞模版
          // 不打印原始模版数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
          if (msg.Data?.Status){
            AddVulnTemplateMsg.value = msg.Data.Msg
            templateModalMode.value="add"
            openAddTemplateModal(false)
          }else{//无法添加漏洞,漏洞数量为0
            $alert.error("Error", msg.Data.Msg,6000)
          }

          break
        }case 'EditVulnToTemplateInit':{//收到添加漏洞模版
          // 不打印原始模版数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
          if (msg.Data?.Status){
            AddVulnTemplateMsg.value = msg.Data.Msg
            openAddTemplateModal(true)
          }else{//无法添加漏洞,漏洞数量为0
            $alert.error("Error", msg.Data.Msg,6000)
          }

          break
        }case 'VulnTemplateListData':{//收到漏洞列表模版数据
          if (!msg.Data || !Array.isArray(msg.Data.data)) {
            console.warn('[VulnTemplateListData] 漏洞模版列表数据格式错误:', msg.Data)
            break
          }
          TCPGetVulnTemplateList(msg.Data)
          break
        }
        case 'DeleteVulnResult':{//删除漏洞结果（磁盘 POC + 数据库 + 扫描节点 + 受影响任务的清理）
          const d = msg.Data || {}
          const deletedIdes: string[] = Array.isArray(d.deletedIdes) ? d.deletedIdes : []
          const delSet = new Set(deletedIdes)
          if (delSet.size > 0) {
            // 真正从界面移除（此前是"点了删除但没发指令"，搜索一下又全回来）
            vulnerabilities.value = (vulnerabilities.value || []).filter((v: any) => !delSet.has(v.VulnIde))
            // 同步清理各搜索词下的勾选快照，避免残留 ID 影响后续全选/分享/模版计算
            vulnSelectionHistory.value.forEach((snap: any) => {
              snap.AddVulnArr = (snap.AddVulnArr || []).filter((id: string) => !delSet.has(id))
              snap.SubVulnArr = (snap.SubVulnArr || []).filter((id: string) => !delSet.has(id))
            })
            if (selectedVuln.value && delSet.has(selectedVuln.value.VulnIde)) {
              selectedVuln.value = null
              fillVulnConf(null)
            }
            deletedIdes.forEach((ide: string) => endEditVuln(ide))
          }

          const errLines = (Array.isArray(d.errors) ? d.errors : []).slice(0, 5)
              .map((e: any) => `${e.VulnIde || ''}: ${e.Reason || ''}`).join('\n')
          if (d.success && !d.failed) {
            let text = t('VulnList.Alert.DeleteVulnDone', { n: d.deleted || 0 })
            if (Array.isArray(d.pausedTasks) && d.pausedTasks.length > 0) {
              text += '\n' + t('VulnList.Alert.DeleteVulnTasksResumed', {
                n: d.pausedTasks.length,
                findings: d.clearedFindings || 0
              })
            }
            $alert.success(t('VulnList.Ctx.DeleteVuln'), text, 5000)
          } else if ((d.deleted || 0) > 0) {
            $alert.warning(t('VulnList.Ctx.DeleteVuln'),
                t('VulnList.Alert.DeleteVulnPartial', { n: d.deleted || 0, m: d.failed || 0 }) + (errLines ? '\n' + errLines : ''), 8000)
          } else {
            $alert.error(t('VulnList.Ctx.DeleteVuln'),
                (d.message || t('VulnList.Alert.DeleteVulnFailed')) + (errLines ? '\n' + errLines : ''), 8000)
          }

          // 成败都重拉：成功时同步列表与模板计数；失败时也让界面回到控制器真实状态
          LoadVulnList(1, searchText.value, IsScopeTemplateOnly.value ? currentTemplateId.value : '')
          refreshChildTemplateList()
          break
        }
        case 'GetGoPocDetailResult':{//编辑 GO 漏洞时收到控制器返回的完整详情（含源码）
          if (msg.Data && msg.Data.VulnIde) {
            fillVulnConf(msg.Data)
          }
          break
        }
        case 'GetWasmPocDetailResult':{//编辑 WASM 漏洞时收到控制器返回的完整详情（源码列表+元数据）
          if (msg.Data && msg.Data.VulnIde) {
            fillVulnConf(msg.Data)
            activeMainTab.value = 'wasmconfig'
          }
          break
        }
        case 'WasmBatchSignResult':{//批量签名 WASM 结果（全选时 d.skipped=被控制器跳过的非 WASM 条数）
          const d = msg.Data || {}
          const skipSuffix = d.skipped ? t('VulnList.Alert.BatchSignSkippedSuffix', { n: d.skipped }) : ''
          if (d.success) {
            $alert.success(t('VulnList.Action.BatchSign'), t('VulnList.Alert.BatchSignDone', { n: d.signed || 0 }) + skipSuffix)
          } else if (d.error) {
            // 控制器明确原因（如全选后无 WASM：勾选为空或过滤后无匹配项）优先展示
            $alert.error(t('VulnList.Action.BatchSign'), d.error, 6000)
          } else {
            $alert.error(t('VulnList.Action.BatchSign'), t('VulnList.Alert.BatchSignPartial', { n1: d.signed || 0, n2: d.failed || 0 }) + skipSuffix + ((d.errors || []).length ? '\n' + (d.errors || []).slice(0, 5).join('\n') : ''), 6000)
          }
          break
        }
        case 'SharePocToMarketResult':{//分享到市场结果
          const d = msg.Data || {}
          if (d.needLogin) {
            // 激活码无效/过期 或 未登录/登录失效：弹出用户中心登录（网络错误不会走到这里）
            pendingShareAfterLogin.value = true
            marketLoggedIn.value = false
            eventBus.emit('open-user-center')
            $alert.warning(t('VulnList.Action.ShareToMarket'), d.error || t('VulnList.Alert.LoginRequired'))
          } else if (d.success) {
            $alert.success(t('VulnList.Action.ShareToMarket'), d.message || t('VulnList.Alert.PocSubmitted'), 5000)
            refreshMarketCompare()
          } else {
            $alert.error(t('VulnList.Action.ShareToMarket'), (d.message || t('VulnList.Alert.ShareFailed')) + ((d.errors || []).length ? '\n' + (d.errors || []).slice(0, 5).join('\n') : ''), 6000)
          }
          break
        }
        case 'SyncMarketHashesResult':{//市场哈希刷新结果
          const d = msg.Data || {}
          if (d.success && Array.isArray(d.results)) {
            applyMarketResults(d.results)
            $alert.success(t('VulnList.Action.MarketCompare'), `已刷新 ${d.results.length} 个 POC 的市场状态`)
          } else {
            $alert.error(t('VulnList.Action.MarketCompare'), d.error || t('VulnList.Alert.RefreshFailed'), 5000)
          }
          break
        }
        case 'GetMarketCompareResultResult':{//市场对比结果（缓存）
          const d = msg.Data || {}
          if (d.success && Array.isArray(d.results)) {
            applyMarketResults(d.results)
            marketLoggedIn.value = !!d.loggedIn
          }
          break
        }
        case 'VulnLoginResult':{//用户中心登录成功 → 同步登录态
          const d = msg.Data || {}
          marketLoggedIn.value = !!d.success
          break
        }
        case 'VulnLogoutResult':{//用户中心退出登录 → 同步登录态
          marketLoggedIn.value = false
          break
        }
        case 'BatchToggleStatusResult':{//批量启停完成 → 提示结果并刷新当前页（Enabled 列已变）
          const d = msg.Data || {}
          if (d.success) {
            $alert.success(t('common.batchToggleStatus'), t('VulnList.Alert.BatchToggleDone', { n1: d.enabled || 0, n2: d.disabled || 0, n3: d.failed || 0 }))
          } else {
            $alert.error(t('common.batchToggleStatus'), d.message || t('VulnList.Alert.SendFailed'))
          }
          LoadVulnList(currentPage.value, searchText.value, currentTemplateId.value)
          break
        }
        default:
          break
      }
      // handleReceivedData(...)
    } catch (err: any) {
      console.error('[vuln_list]❌ handleReceivedData 异常:', err.stack)
    }
  })
}



// 右键菜单关闭（2026-11-05）：统一走 handleGlobalCtxClose（目标不在菜单内即关闭）。
// 旧实现豁免 .vuln-list-table-row——本意是"漏洞行右键要重新开菜单"，但 POC 模板列表的行
// 也是这个 class，导致在模板列表上右键时旧菜单残留；漏洞行的重开由行自身 contextmenu
// 事件负责（VulnListPanel 行已加 .stop，不会冒泡到这里），此处不再需要豁免。

onMounted(async (): Promise<void>=> {
  vuln_list_TcpOnReceiveGoData()
  fillVulnConf(null)

  // 首屏补拉（2026-10-14，见 ensureFirstScreenData 注释与 CLAUDE.md 3.624）：
  // 本组件常驻挂载、onMounted 早于 App 注册 IPC 接收器，首屏请求的回包可能整条丢掉。
  eventBus.on('tcp-listeners-ready', ensureFirstScreenData)
  unsubTcpStatus = tcpBus.onStatusChange((status: any) => {
    if (status?.connected) ensureFirstScreenData()
  })

  // 用户中心登录/退出事件：登录成功后刷新市场状态，若此前在等待分享则自动重试
  eventBus.on('user-center-logged-in', () => {
    marketLoggedIn.value = true
    refreshMarketCompare()
    if (pendingShareAfterLogin.value) {
      pendingShareAfterLogin.value = false
      // 用记录下来的档位重试：否则用户选的「分享为 VIP POC」会在登录后悄悄降级成免费 POC
      shareToMarket(pendingShareVip.value)
    }
  })
  eventBus.on('user-center-logged-out', () => {
    marketLoggedIn.value = false
  })

  // 扫描结果树右键「跳转到POC模板列表」（2026-09-24）：切到本页的「POC模板列表」子页签，
  // 并把该漏洞的 VulnIde 填进搜索框后检索（控制器侧 VulnIde 参与匹配，
  // 见 DBSQL/DbService/VulnListNew.go 的 GetGlobalPocPool）。
  // App.vue 负责切到 tab 5，这里只负责「子页签 + 搜索」。
  eventBus.on('jump-to-poc-template', applyPocTemplateJump)

  //程序启动时，立刻根据当前的初始变量，显式建立第一个干净的初始快照锚点！
  // 确保一进来队列里就有一个受控的底层对象，避免反查真空
  vulnSelectionHistory.value = [{
    SearchKey: searchText.value || "",
    IsScopeTemplateOnly: IsScopeTemplateOnly.value, // 与你 ref 的默认值保持强一致
    SelectAll: false,
    AddVulnArr: [],
    SubVulnArr: [],
    Touched: false
  }]

  // 获取 POC 多语言语言清单（漏洞配置编辑器语言下拉框数据源，控制器为权威）
  window.api?.TcpSend("MainGui", "GetPocLanguageList", "", "", JSON.stringify({ CommandA: "GetPocLanguageList", Data: {} }))

  // 获取远程漏洞列表
  await LoadVulnList(1, "", "")
  // 获取本地 POC 与市场的对比结果（控制器缓存，避免每次进页面都拉取市场）
  window.api?.TcpSend("MainGui", "GetMarketCompareResult", "", "", JSON.stringify({ CommandA: "GetMarketCompareResult", Data: {} }))

  // 右键菜单全局关闭钩子（2026-11-05）：mousedown 必须用捕获阶段——漏洞行大量单元格
  // @click.stop 挡住了冒泡，只有捕获能保证"点击列表任意位置都关菜单"。
  document.addEventListener('mousedown', handleGlobalCtxClose, true)
  document.addEventListener('click', handleGlobalCtxClose)
  document.addEventListener('contextmenu', handleGlobalCtxClose)
})

onUnmounted((): void => {
  if (unsubscribeTcp) { unsubscribeTcp(); unsubscribeTcp = null }
  if (unsubTcpStatus) { unsubTcpStatus(); unsubTcpStatus = null }
  eventBus.off('tcp-listeners-ready', ensureFirstScreenData)
  eventBus.off('user-center-logged-in')
  eventBus.off('user-center-logged-out')
  eventBus.off('jump-to-poc-template', applyPocTemplateJump)
  // 右键菜单全局关闭钩子清理（2026-11-05）：capture 监听必须带同样的 capture 标志才能移除
  document.removeEventListener('mousedown', handleGlobalCtxClose, true)
  document.removeEventListener('click', handleGlobalCtxClose)
  document.removeEventListener('contextmenu', handleGlobalCtxClose)
})
</script>

<style src="@/components/css/VulnList/VulnList.css" scoped></style>
