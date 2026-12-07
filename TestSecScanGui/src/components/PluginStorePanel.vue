<template>
  <section class="ps-panel">
    <!-- 顶部工具栏（2026-10-19 重排）：左侧=分段式页签，右侧=列表操作。
         原先是"描边按钮 + 选中填充蓝底"的一排按钮（用户反馈：丑），现改为分段控件
         （外层浅色轨道 + 选中项白底浮起 + 主题色文字），并在页签与操作按钮之间插入弹性间距。 -->
    <div class="ps-toolbar">
      <div class="ps-tabs" role="tablist">
        <button class="ps-tab-item" :class="{ 'ps-tab-item-active': activeTab === 'store' }" @click="activeTab = 'store'">{{ $t('common.pluginStore') }}</button>
        <button class="ps-tab-item" :class="{ 'ps-tab-item-active': activeTab === 'mine' }" @click="activeTab = 'mine'">{{ $t('PluginStore.Tab.MyPlugins') }}</button>
        <!-- 插件管理 tab（2026-09-29）：原先是 App.vue 里一条**常驻在 .function-area 底部**的
             「插件管理」按钮条，因为不带到任何 tab 条件，每个页面底部都会渲染出来（用户报障）。
             这里把管理面板收进插件商店页的一个 tab——既不占别的页面，功能也没丢。 -->
        <button class="ps-tab-item" :class="{ 'ps-tab-item-active': activeTab === 'manage' }" @click="activeTab = 'manage'">{{ $t('common.pluginManage') }}</button>
        <!-- 设置 tab（2026-10-12）：插件目录沙箱 —— 插件访问自身目录以外路径的唯一注册表 -->
        <button class="ps-tab-item" :class="{ 'ps-tab-item-active': activeTab === 'settings' }" @click="activeTab = 'settings'">{{ $t('common.settings') }}</button>
        <!-- 编辑态子 tab（2026-09-26 大整合）：基本信息/插件详情页/插件配置 已并入源码编辑左侧栏，只留一个 tab -->
        <template v-if="activeTab === 'source'">
          <button class="ps-tab-item ps-tab-item-active" @click="activeTab = 'source'">{{ $t('common.sourceEdit') }}</button>
        </template>
      </div>
      <!-- 列表类操作只在商店/我的插件页有意义：设置页里的「刷新/全选/下载/分享」会误触发列表请求 -->
      <template v-if="activeTab !== 'settings'">
        <span class="ps-spacer"></span>
        <button class="ps-btn2 ps-btn2-plain" :disabled="loading" @click="refreshAll">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/></svg>
          {{ $t('common.refresh') }}
        </button>
        <button class="ps-btn2 ps-btn2-plain" @click="createSample">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="12" y1="18" x2="12" y2="12"/><line x1="9" y1="15" x2="15" y2="15"/></svg>
          {{ $t('PluginStore.Action.NewSample') }}
        </button>
        <button class="ps-btn2 ps-btn2-plain" @click="toggleSelectAll">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 11 12 14 22 4"/><path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/></svg>
          {{ allSelected ? $t('PocStore.Action.DeselectAll') : $t('common.selectAll') }}
        </button>
        <!-- 下载只对「插件商店」有意义的市场记录生效：我的插件页里多为本地 uuid，
             对它下发 DownloadPluginMarket 只会得到 0/N（用户报障的误导性提示） -->
        <button v-if="activeTab === 'store'" class="ps-btn2 ps-btn2-primary" :disabled="!selectedUuids.length" @click="downloadSelected">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
          {{ $t('PluginStore.Action.DownloadSelected', { n: selectedUuids.length }) }}
        </button>
        <!-- 安装入口（2026-11-02）：此前只有右键菜单里有，且未下载时根本不出现，
             用户找不到"下载后怎么装"。这里对已下载的选中项常显批量安装。 -->
        <button v-if="selectedDownloadedCount > 0" class="ps-btn2 ps-btn2-success" @click="installSelected">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="2" width="20" height="8" rx="2"/><rect x="2" y="14" width="20" height="8" rx="2"/><line x1="6" y1="6" x2="6.01" y2="6"/><line x1="6" y1="18" x2="6.01" y2="18"/></svg>
          {{ $t('PluginStore.Action.InstallSelected', { n: selectedDownloadedCount }) }}
        </button>
        <button class="ps-btn2 ps-btn2-share" :disabled="!selectedUuids.length" @click="shareSelected">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><line x1="8.59" y1="13.51" x2="15.42" y2="17.49"/><line x1="15.41" y1="6.51" x2="8.59" y2="10.49"/></svg>
          {{ $t('PluginStore.Action.ShareSelected') }}
        </button>
      </template>
    </div>

    <!-- 全宽搜索条（2026-11-07 重构）：搜索框铺满整行（原先是塞在左栏顶部的一小条），
         统计胶囊并入搜索条右侧——总数/已下载/未下载/已安装（基于全量列表）。
         管理页有自己的表格过滤、设置页是沙箱登记表，都不需要搜索条。 -->
    <div v-if="activeTab !== 'manage' && activeTab !== 'settings'" class="ps-searchbar">
      <div class="ps-searchbox">
        <span class="ps-searchbox-icon">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        </span>
        <input v-if="activeTab === 'store'" v-model="keyword" class="ps-search" :placeholder="$t('PluginStore.Ph.Search')" @keyup.enter="onSearch">
        <input v-else v-model="mineKeyword" class="ps-search" :placeholder="$t('PluginStore.Ph.SearchMine')">
      </div>
      <div class="ps-stats">
        <span class="ps-stat-item ps-stat-total">{{ $t('PluginStore.Field.Total') }} <span class="ps-stat-num">{{ stats.total }}</span></span>
        <span class="ps-stat-item ps-stat-downloaded">{{ $t('PluginStore.Status.Downloaded') }} <span class="ps-stat-num">{{ stats.downloaded }}</span></span>
        <span class="ps-stat-item ps-stat-not">{{ $t('common.notDownloaded') }} <span class="ps-stat-num">{{ stats.notDownloaded }}</span></span>
        <span class="ps-stat-item ps-stat-installed">{{ $t('PluginStore.Status.Installed') }} <span class="ps-stat-num">{{ stats.installed }}</span></span>
      </div>
    </div>

    <!-- 插件管理 tab（2026-09-29）：启用/停用 + contributes.config 自动表单。
         2026-09-29 前它是 App.vue 里一条常驻 .function-area 底部的按钮条（每个页面都渲染，用户报障）。 -->
    <div v-if="activeTab === 'manage'" class="ps-manage-host">
      <PluginManagerPanel @changed="pluginEnabledChanged" />
    </div>

    <!-- 设置 tab（2026-10-12）：插件目录沙箱。
         所有插件读/写/创建/执行「自身插件目录以外」的路径都必须先在此登记；
         插件可运行时自动登记（不带权限），由管理员逐条授权。 -->
    <div v-else-if="activeTab === 'settings'" class="ps-settings-host">
      <PluginFsSandbox />
    </div>

    <!-- 源码编辑 tab（2026-09-26 大整合）：左侧=基本信息/插件详情页/插件配置/源码文件 + 目标切换（GUI/控制器/扫描节点/AiAgent）+ 文件树；
         右侧=对应表单或 CodeMirror（源码存在控制器上） -->
    <PluginSourceEditor
      v-if="activeTab === 'source' && editingPlugin"
      :plugin="editingPlugin"
      @back="activeTab = 'mine'"
      @saved="refreshLocal"
    />

    <!-- 列表：插件商店（分页）/ 我的插件（全量）。
         2026-09-28（用户要求）：改为**左列表 + 右详情**分栏——左侧插件基本信息垂直排列，
         点击即选中；右侧面板展示该插件的完整详情（基本信息 + 介绍 + 详情页图文）。
         2026-11-07（用户要求）：左右栏之间加**可拖拽分割条**（宽度持久化 localStorage）；
         右栏默认展示列表第一个插件（见下方 watch displayPlugins）。 -->
    <template v-else-if="activeTab !== 'manage' && activeTab !== 'settings'">
      <div ref="splitEl" class="ps-split" :style="{ '--split': splitPct + '%' }">
        <!-- 左栏：插件列表（垂直排列；搜索已上移到整行搜索条） -->
        <div class="ps-list-col">
          <!-- 空白处右键（2026-10-19）：弹出列表级菜单（刷新 / 全选 / 下载选中 / 新建样本…）。
               卡片上的右键用 .stop 拦住，避免冒泡到这里被当成"空白处"再开一次菜单。 -->
          <div class="ps-grid-scroller" @contextmenu.prevent="onBlankCtxMenu($event)">
            <div class="ps-card-grid">
              <!-- 插件卡片包裹层：右键弹出插件操作菜单（安装/下载/签名/停用/卸载…） -->
              <div
                  v-for="item in displayPlugins"
                  :key="item.uuid"
                  class="ps-card-wrap"
                  @contextmenu.prevent.stop="onCardCtxMenu($event, item)"
              >
                <PluginStoreCard
                    :item="item"
                    :selected="selectedUuids.includes(item.uuid)"
                    :downloaded="isDownloadedUuid(item.uuid)"
                    :installed="isInstalledItem(item)"
                    :enabled-state="enabledStateOf(item)"
                    :sign-state="signBadgeOf(item)"
                    :active="previewUuid === item.uuid"
                    @toggle-select="toggleSelect"
                    @preview="previewPlugin"
                    @open-detail="openDetail"
                    @edit="openSource"
                    @download="downloadOne"
                    @install="installOne"
                />
              </div>
              <div v-if="!displayPlugins.length" class="ps-empty">
                {{ loading ? $t('PluginStore.Status.Loading') : $t('PluginStore.Empty.NoPlugins') }}
              </div>
            </div>
          </div>
        </div>

        <!-- 可拖拽分割条：按住左右拖动调节两栏宽度（2026-11-07） -->
        <div class="ps-splitter" :class="{ 'ps-splitter-dragging': splitDragging }" @mousedown.prevent="startSplitDrag"></div>

        <!-- 右栏：选中插件的详情面板 -->
        <PluginDetailPane
            class="ps-detail-col"
            :plugin="previewItem"
            :downloaded="!!previewItem && isDownloadedUuid(previewItem.uuid)"
            :installed="!!previewItem && isInstalledItem(previewItem)"
            :enabled-state="previewItem ? enabledStateOf(previewItem) : ''"
            :sign-state="previewItem ? signBadgeOf(previewItem) : ''"
            @open-detail="openDetail"
            @edit="openSource"
            @download="downloadOne"
            @install="installOne"
        />
      </div>

      <!-- 分页（仅插件商店 tab） -->
      <div v-if="activeTab === 'store'" class="ps-footer">
        <span>{{ $t('common.totalRows', { n: total }) }}</span>
        <button class="ps-btn" :disabled="page <= 1" @click="goPage(page - 1)">{{ $t('common.prevPage') }}</button>
        <span>{{ page }} / {{ totalPages }}</span>
        <button class="ps-btn" :disabled="page >= totalPages" @click="goPage(page + 1)">{{ $t('common.nextPage') }}</button>
      </div>
    </template>

    <!-- 插件右键菜单（2026-09-27 重排+主题化；2026-10-19 补全列表类功能）：
         ① 下载/安装放最前（最高频）；② 列表操作（刷新/全选）；③ 签名/分享/复制等开发类居中；
         ④ 停用/卸载/删除等危险操作放最后；分组间加分割线；配色走 --tss-* 语义变量，夜间模式跟随主题。

         ★ 2026-10-19（用户报障）：**插件商店页右键此前对未下载插件直接不给菜单**（只弹一句提示），
         且菜单里没有「刷新 / 全选 / 下载选中」这些列表级功能（它们只在顶部工具栏）。
         现在：卡片右键与**列表空白处右键**都能弹出本菜单；下载/安装/停用/卸载等按作用域状态显隐：
           · 未下载 → 只给「下载 + 列表操作」；
           · 已下载 → 追加 安装 / 签名 / 分享 / 复制 / 删除本地；
           · 已安装 → 追加 停用|启用 / 卸载。 -->
    <Teleport to="body">
      <div v-if="signMenu.visible" class="ps-sign-menu" :style="{ top: signMenu.y + 'px', left: signMenu.x + 'px' }" v-ctx-fit @click.stop>
        <div class="ps-sign-menu-head">
          {{ signMenu.item?.name || signMenu.item?.uuid || $t('PluginStore.Label.CtxMenu') }}
          <!-- 2026-09-27：勾选集合非空时菜单全部功能作用于选中项（下载/安装/签名/分享/停用/卸载/删除），头部标注作用域 -->
          <span v-if="ctxCount > 0" class="ps-sign-menu-scope">{{ $t('PluginStore.Hint.SelectedCount', { n: ctxCount }) }}</span>
        </div>
        <!-- 未下载提示：菜单照常弹出（杜绝"右键没反应"），只是本地类操作不列出 -->
        <div v-if="signMenu.item && !ctxScopeHasDownloaded" class="ps-sign-menu-hint">{{ $t('PluginStore.Hint.NotDownloadedNoCtxMenu') }}</div>

        <div v-if="ctxCount > 0 && ctxScopeHasMarket" class="ps-sign-menu-item ps-sign-menu-strong" @click="downloadCtx">{{ $t('PluginStore.Action.DownloadSelected', { n: ctxCount }) }}</div>
        <div v-else-if="signMenu.item && ctxScopeHasMarket" class="ps-sign-menu-item ps-sign-menu-strong" @click="downloadCtx">{{ $t('common.download') }}</div>
        <div v-if="ctxScopeHasDownloaded" class="ps-sign-menu-item" @click="installToGui(signMenu.item?.uuid)">{{ $t('PluginStore.Action.InstallToGui') }}</div>
        <div class="ps-sign-menu-sep"></div>

        <!-- 列表操作（此前只在顶部工具栏，右键菜单里没有） -->
        <div class="ps-sign-menu-item" @click="refreshCtx">{{ $t('common.refresh') }}</div>
        <div class="ps-sign-menu-item" @click="toggleSelectAllCtx">{{ allSelected ? $t('PocStore.Action.DeselectAll') : $t('common.selectAll') }}</div>
        <div class="ps-sign-menu-sep"></div>

        <!-- 本地插件开发（签名/分享/复制，均要求控制器本地已有该插件目录） -->
        <div v-if="ctxScopeHasDownloaded" class="ps-sign-menu-item" @click="signOne">{{ $t('PluginStore.Action.OneClickSignFull') }}</div>
        <div v-if="ctxScopeHasDownloaded" class="ps-sign-menu-item" @click="refreshLocal">{{ $t('PluginStore.Action.RefreshSignStatus') }}</div>
        <div v-if="ctxScopeHasDownloaded" class="ps-sign-menu-item" @click="shareOne(0)">{{ $t('PluginStore.Share.Free') }}</div>
        <div v-if="ctxScopeHasDownloaded" class="ps-sign-menu-item" @click="shareOne(1)">{{ $t('PluginStore.Share.Vip') }}</div>
        <div v-if="ctxScopeHasDownloaded" class="ps-sign-menu-item" @click="copyPlugin">{{ $t('PluginStore.Action.CopyPlugin') }}</div>
        <div class="ps-sign-menu-item" @click="createSample">{{ $t('PluginStore.Action.CreateDefaultSample') }}</div>
        <div v-if="ctxScopeHasDownloaded || ctxScopeHasInstalled" class="ps-sign-menu-sep"></div>

        <!-- 安装态管理：右键项/选中集合里存在已安装插件时显示（批量停用/卸载作用于其中的已安装项）；
             删除本地插件（危险）在末尾 -->
        <div
            v-if="ctxScopeHasInstalled"
            class="ps-sign-menu-item"
            @click="togglePluginEnabled"
        >{{ ctxToggleWillEnable ? $t('common.enabled') : $t('common.deactivate') }}</div>
        <div v-if="ctxScopeHasInstalled" class="ps-sign-menu-item ps-sign-menu-warn" @click="uninstallFromGui(signMenu.item?.uuid)">{{ $t('PluginStore.Action.Uninstall') }}</div>
        <div v-if="ctxScopeHasDownloaded" class="ps-sign-menu-item ps-sign-menu-danger" @click="deleteLocal">{{ $t('PluginStore.Action.DeleteLocal') }}</div>
        <div class="ps-sign-menu-sep"></div>
        <div class="ps-sign-menu-item ps-sign-menu-dim" @click="signMenu.visible = false">{{ $t('common.close') }}</div>
      </div>
    </Teleport>

    <!-- 插件介绍弹窗（未下载插件点击卡片时打开） -->
    <div v-if="detailPlugin" class="ps-modal-mask" @click.self="detailPlugin = null">
      <div class="ps-modal">
        <div class="ps-modal-head">
          <h3 style="margin:0; font-size:15px;">{{ detailTitle }}</h3>
          <button class="ps-btn" @click="detailPlugin = null">{{ $t('common.close') }}</button>
        </div>
        <div class="ps-modal-body">
          <div class="ps-info-block ps-info-block--editor">
            <div class="ps-info-title">{{ $t('common.pluginIntro') }}</div>
            <!-- 2026-09-26：详情介绍用 MdEditorPane（默认渲染态可粘贴图片，右上「编辑原文」切源码） -->
            <MdEditorPane v-model="detailDraftMd" :upload-image="uploadDetailImage" class="ps-intro-editor" />
          </div>
          <!-- 2026-10-19：标签全部走语言键（此前内联中文，英文模式下整排仍是中文） -->
          <div class="ps-info">
            <span>UUID: {{ detailPlugin.uuid }}</span>
            <span>{{ $t('PluginStore.Field.Author') }}: {{ detailPlugin.author || '-' }}</span>
            <span>{{ $t('PluginStore.Field.InstallPath') }}: {{ detailTargets }}</span>
            <span>{{ $t('common.language') }}: {{ String(detailPlugin.language || 'cn').toUpperCase() }}</span>
            <span v-if="detailPlugin.version">{{ $t('PluginStore.Field.Version') }}: {{ detailPlugin.version }}</span>
            <span v-if="Number(detailPlugin.vip) === 1">{{ $t('common.vipYes') }}</span>
            <span v-if="detailPlugin.vulnLevel">{{ $t('PluginStore.Field.Level') }}: {{ detailPlugin.vulnLevel }}</span>
            <span v-if="detailPlugin.vulnCveId">CVE: {{ detailPlugin.vulnCveId }}</span>
          </div>
          <div v-if="detailVulnDesc" class="ps-info-block" style="margin-top:12px;">
            <div class="ps-info-title">{{ $t('common.vulnDesc') }}</div>
            <div class="ps-desc-text">{{ detailVulnDesc }}</div>
          </div>
        </div>
        <div class="ps-modal-foot">
          <button class="ps-btn ps-btn-primary" :disabled="savingDetailsMd" @click="saveDetailsMd">{{ $t('PluginStore.Action.SaveDetails') }}</button>
          <button v-if="isDownloadedUuid(detailPlugin.uuid)" class="ps-btn" @click="openEditor(detailPlugin)">{{ $t('PluginStore.Action.Edit') }}</button>
          <button v-else class="ps-btn" @click="downloadOne(detailPlugin)">{{ $t('common.download') }}</button>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
// 插件商店父组件：负责列表加载/跨页全选/批量下载分享/已下载状态/统计条/编辑 tab 编排。
// 结构：src/components/PluginStorePanel.vue（父） + subcomponent/PluginStore/（子组件）。
import { ref, reactive, computed, onMounted, onUnmounted, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import tcpBus from '@/components/js/utils/tcpBus'
import MdEditorPane from '@/components/subcomponent/Encoding/MdEditorPane.vue'
import { renderMarkdown } from '@/components/js/utils/markdown'
import { $alert } from '@/components/js/utils/alert'
import { platformError } from '@/components/js/utils/platformError'
import { pluginInstallUuid } from '@/components/js/utils/pluginIdentity'
import PluginStoreCard from '@/components/subcomponent/PluginStore/PluginStoreCard.vue'
import PluginDetailPane from '@/components/subcomponent/PluginStore/PluginDetailPane.vue'
import PluginSourceEditor from '@/components/subcomponent/PluginStore/PluginSourceEditor.vue'
import PluginManagerPanel from '@/plugin/PluginManagerPanel.vue'
import PluginFsSandbox from '@/components/subcomponent/PluginStore/PluginFsSandbox.vue'
import '@/components/subcomponent/PluginStore/PluginStore.css'
import { getLoadedPlugins, isPluginEnabled, setPluginEnabled } from '@/plugin/pluginHost'


const { t } = useI18n()
const { locale } = useI18n()

// ===== 状态 =====
const activeTab = ref<'store' | 'mine' | 'source' | 'manage' | 'settings'>('store')
const plugins = ref<any[]>([])       // 商店页当前分页数据
const allPlugins = ref<any[]>([])    // 全量数据（我的插件页 + 统计 + 跨页全选）
const localUuids = ref<string[]>([]) // 控制器本地已下载 uuid 列表
const localItems = ref<any[]>([])    // 控制器本地插件状态（名称/签名状态/目标）
const downloadedSet = computed(() => new Set(localUuids.value))
// GUI 已安装集合（GuiConfig/plugins/<uuid> 安装副本，pluginHost 加载结果）
const installedIds = ref<Set<string>>(new Set())
// 插件启用状态映射（2026-09-26）：pluginHost 的 localStorage 停用表，供右键菜单与卡片胶囊
const pluginEnabledMap = reactive<Record<string, boolean>>({})
function refreshInstalled(): void {
  const all = getLoadedPlugins()
  installedIds.value = new Set(all.map((p: any) => p.pluginId))
  for (const p of all) pluginEnabledMap[p.pluginId] = isPluginEnabled(p.pluginId)
}
// 插件管理 tab 里切换启用/停用后：刷新本页状态 + 广播事件让 App.vue 重建插件页签与静态挂载入口
// （2026-09-29：PluginManagerPanel 从 App.vue 底部常驻条移入本页 tab，此处补回它原本
//  `@changed="refreshPluginTabs"` 的联动——漏了会让停用的插件入口留在左侧树里点不开）。
function pluginEnabledChanged(): void {
  refreshInstalled()
  window.dispatchEvent(new CustomEvent('tss-plugin-enabled-changed', { detail: {} }))
}
const installedSet = computed(() => installedIds.value)
const localMap = computed(() => Object.fromEntries((localItems.value || []).map((i: any) => [i.uuid, i])))
// 商店下载的插件：市场列表记录是**瘦身**的（不带 details 详情页图文等重字段），
// 而右侧详情面板 / 详情弹窗 / 源码编辑器的「插件详情页」tab 都读 item.details
// ⇒ 全部表现为"空白"（2026-11-07 用户报障：所有插件详情页都是空的）。
// 修复：已下载的条目用控制器本地清单（读的本机 info.yaml，即真实随包内容）补齐缺失字段。
function mergeLocalPluginDetails(p: any): any {
  const local = localMap.value[localUuidOf(p.uuid)]
  if (!local) return p
  const merged = { ...p }
  if (!merged.details || !Object.keys(merged.details).length) merged.details = local.details || undefined
  if (!merged.author) merged.author = local.author || ''
  if (!merged.version) merged.version = local.version || ''
  if (!merged.website) merged.website = local.website || ''
  return merged
}
// 本地插件右键签名菜单
const signMenu = reactive({ visible: false, x: 0, y: 0, item: null as any })
const total = ref(0)
const page = ref(1)
const pageSize = 20
const keyword = ref('')
const mineKeyword = ref('') // 我的插件页本地搜索关键字
const selectedUuids = ref<string[]>([])
const loading = ref(false)
const editingPlugin = ref<any>(null) // 当前编辑插件（编辑 tab）
const detailPlugin = ref<any>(null)  // 介绍弹窗插件
// 右侧详情面板当前展示的插件 uuid（2026-09-28 左右分栏：单击卡片 = 选中并在右栏看详情）
const previewUuid = ref<string>('')
// 右栏展示对象：从当前显示列表里按 uuid 取最新的那一份（列表刷新/状态变化时右栏跟着更新）
const previewItem = computed<any>(() => {
  if (!previewUuid.value) return null
  return (displayPlugins.value || []).find((p: any) => p.uuid === previewUuid.value) || null
})

// ── 左右分栏可拖拽分割（2026-11-07，用户要求）──
// 左栏宽度 = ps-split 宽度的百分比，经 CSS 变量 --split 注入；拖拽结束持久化 localStorage，
// 下次进入保持用户上次的布局。窄窗口（<900px）由 CSS 退回上下堆叠并隐藏分割条。
const SPLIT_STORAGE_KEY = 'tss.pluginstore.splitPct'
const splitEl = ref<HTMLElement | null>(null)
const splitDragging = ref(false)
const splitPct = ref<number>((() => {
  const saved = Number(localStorage.getItem(SPLIT_STORAGE_KEY))
  return Number.isFinite(saved) && saved >= 20 && saved <= 78 ? saved : 40
})())
function startSplitDrag(): void {
  splitDragging.value = true
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
  window.addEventListener('mousemove', onSplitMove)
  window.addEventListener('mouseup', endSplitDrag)
}
function onSplitMove(e: MouseEvent): void {
  if (!splitDragging.value || !splitEl.value) return
  const rect = splitEl.value.getBoundingClientRect()
  if (!rect.width) return
  const pct = ((e.clientX - rect.left) / rect.width) * 100
  splitPct.value = Math.min(78, Math.max(20, pct)) //两端留最小可用宽度
}
function endSplitDrag(): void {
  splitDragging.value = false
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  window.removeEventListener('mousemove', onSplitMove)
  window.removeEventListener('mouseup', endSplitDrag)
  localStorage.setItem(SPLIT_STORAGE_KEY, String(Math.round(splitPct.value)))
}

// 全局语言缓存：供卡片组件（无 i18n 实例）读取当前语言
;(window as any).__PS_LOCALE__ = locale.value
watch(locale, (v) => { (window as any).__PS_LOCALE__ = v })

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)))
// 全选状态按**当前页签的实际列表**判定（2026-09-25 修复"我的插件点全选没反应"：
// 此前商店/我的插件两页都基于在线全量 allPlugins —— 我的插件页里若全量尚未加载（或加载失败）
// every() 对空集恒 false 且点击后 map 出空数组，表现为"点了没反应"；且本地独有插件
// （localOnly，不在在线列表里）永远选不中。现在：商店页=跨页全选（allPlugins），我的插件页=displayPlugins（在线+本地独有）。
const allSelected = computed(() => {
  const scope = activeTab.value === 'mine' ? displayPlugins.value : allPlugins.value
  return scope.length > 0 && scope.every((p: any) => selectedUuids.value.includes(p.uuid))
})

// 当前显示列表：商店=分页数据；我的插件=**已下载**的插件（本地独有的一并纳入）
//
// ★ 2026-10-13 修（用户报障：右键没反应 + 分享报"本地插件目录不存在"）：
// 此前「我的插件」= 商店在线**全量** ∪ 本地独有。商店全量里含**未下载**的记录
// （`plugin-<32hex>` 商店记录 uuid，本地 `CtlConfig/plugins/<uuid>/Plugin` 并不存在），
// 于是列表里混进一堆"我的插件"其实从没下载过，引发两个连锁故障：
//   ① 右键静默无菜单 —— `onCardCtxMenu` 对"非本地/未下载"直接 `return`（本意是"没下载的
//      插件没什么可操作"，但用户看到的是"卡片右键没反应"）；
//   ② 分享打包失败 —— `pluginCollectLocal` 找不到 `CtlConfig/plugins/<uuid>/Plugin`，
//      逐条报"本地插件目录不存在（可能未下载）"（正是这条报错的字面含义）。
// 「我的插件」的语义就是"我本机有的插件" ⇒ 只保留**已下载**（本地目录存在）的：
//   判定用 downloadedSet（localUuids，控制器扫目录得出）与商店项上的 downloaded 标记取并集；
//   本地独有插件（商店里没有、但本机有）照旧显示。
const displayPlugins = computed(() => {
  if (activeTab.value === 'store') return plugins.value
  const store = (allPlugins.value || [])
      .filter((p: any) => downloadedSet.value.has(p.uuid) || p.downloaded === true)
      .map(mergeLocalPluginDetails)
  // 去重（2026-11-02 方案 B）：商店记录的安装身份是 sourceUuid，本地同源目录也是这个 uuid。
  // 两者同时出现在「我的插件」页会显示两张一模一样的卡片，故按「记录 uuid + 安装 uuid」双重 known 过滤。
  const known = new Set<string>()
  for (const p of store) {
    known.add(String(p.uuid || ''))
    const inst = pluginInstallUuid(p)
    if (inst) known.add(inst)
  }
  const locals = (localItems.value || [])
      .filter((i: any) => !known.has(i.uuid))
      .map((i: any) => ({
        uuid: i.uuid,
        installUuid: i.installUuid || i.uuid,
        name: i.name || i.uuid,
        description: t('PluginStore.Hint.LocalPlugin'),
        // 2026-09-28：作者透传（控制器 pluginLocalItem.Author）——此前不传，「我的插件」作者恒为空
        author: i.author || '',
        installTargets: i.targets || [],
        language: 'cn',
        // 2026-09-26：透传控制器返回的多语言元数据与详情页图文（修复"列表名称是 uuid/编辑全空/详情没有内容"）
        languages: i.languages || (i.name ? { cn: { name: i.name, description: t('PluginStore.Label.LocalPlugin') } } : undefined),
        details: i.details || undefined,
        version: i.version || '',
        website: i.website || '',
        localOnly: true,
        signed: !!i.signed,
      }))
  let list = [...store, ...locals]
  // 我的插件页本地搜索（按名称 / UUID 过滤）
  const kw = mineKeyword.value.trim().toLowerCase()
  if (kw) {
    list = list.filter((p: any) => {
      const name = (langPick(p, 'name') || p.name || p.uuid || '').toLowerCase()
      return name.includes(kw) || String(p.uuid || '').toLowerCase().includes(kw)
    })
  }
  return list
})

// 默认展示第一个插件（2026-11-07，用户要求"右侧区域默认应该显示第一个插件的内容"）：
// 列表加载完成 / 切换页签 / 搜索过滤后，当前预览对象不在列表里时自动落到第一项——
// 用户手动点选过的插件在列表未变时保持不动。（本 watch 必须在 displayPlugins 之后注册）
watch(displayPlugins, (list) => {
  if (!list || !list.length) {
    previewUuid.value = ''
    return
  }
  if (!list.some((p: any) => p.uuid === previewUuid.value)) {
    previewUuid.value = list[0].uuid
  }
})

// ===== 本地插件一键签名 =====
function isLocal(uuid: string): boolean {
  return !!localMap.value[uuid]
}
// 纯 GUI 插件（installTargets 只声明 gui）：没有 controller/scan 的 build/*.wasm，
// 签名对它没有意义 —— 控制器只对 Controller/scan 目标的 wasm 做签名与验签。
// 故这类插件卡片不显示「已签名 / 未签名」标识（2026-09-27 用户反馈：很多纯 GUI
// 插件挂着"未签名"，误导用户以为需要处理）。
// 注意：未声明 installTargets 的插件按控制器既有口径（gui+scan 兼容）处理 → 仍显示标识。
function isGuiOnly(item: any): boolean {
  const targets = targetsOf(item)
  return targets.length > 0 && targets.every((x: string) => String(x).toLowerCase() === 'gui')
}
function showSignBadge(item: any): boolean {
  return isLocal(localUuidOf(item?.uuid)) && !isGuiOnly(item)
}
// 本地签名状态：按安装身份取本地清单（商店记录 UUID 不一定是本地目录名）
function isSignedItem(item: any): boolean {
  const local = localMap.value[localUuidOf(item?.uuid)]
  return !!local?.signed
}
// 签名三态（2026-11-07）：'ok'=已签名 / 'none'=未签名 / 'mismatch'=签名错误（签名与内容
// 不匹配，需重签）/ ''=不显示（未下载或纯 GUI 插件）。控制器旧版没有 signState 字段时
// 回退 signed 布尔（旧版也无 mismatch 检测能力）。
function signStateOfUuid(uuid: string): string {
  const local = localMap.value[localUuidOf(uuid)]
  if (!local) return ''
  const s = String(local.signState || '')
  if (s === 'ok' || s === 'none' || s === 'mismatch') return s
  return local.signed ? 'ok' : 'none'
}
// 卡片/详情徽章用的三态（未下载或纯 GUI 插件返回 ''，不显示签名标识）
function signBadgeOf(item: any): string {
  if (!item?.uuid || !showSignBadge(item)) return ''
  return signStateOfUuid(String(item.uuid))
}
// 「控制器本地已有」判定：本地清单（localUuids）或商店项上的 downloaded 标记，取并集。
// 安装/签名/分享/复制/删除本地等**本地类操作**都以它为前提（控制器要能读到插件目录）。
// 2026-11-02 方案 B：商店记录 UUID 只是别名，本地目录与各端安装目录都用源 UUID（installUuid）。
function findPluginItem(uuid: string): any {
  const u = String(uuid || '').trim()
  if (!u) return null
  return (plugins.value || []).find((p: any) => p.uuid === u)
      || (allPlugins.value || []).find((p: any) => p.uuid === u)
      || (localItems.value || []).find((i: any) => i.uuid === u)
      || null
}
// 请求 uuid（可能是商店记录 UUID）→ 安装 UUID。商店条目取 sourceUuid；本地条目取 installUuid/uuid。
function installUuidForUuid(uuid: string): string {
  const u = String(uuid || '').trim()
  if (!u) return ''
  const item = findPluginItem(u)
  return pluginInstallUuid(item) || u
}
// 本地目录 UUID：商店记录 UUID 若映射到本机的源 UUID，返回源 UUID；否则原样返回。
function localUuidOf(uuid: string): string {
  const u = String(uuid || '').trim()
  if (!u) return ''
  if (isLocal(u)) return u
  const install = installUuidForUuid(u)
  return install && isLocal(install) ? install : u
}
function isDownloadedUuid(uuid: string): boolean {
  const u = String(uuid || '').trim()
  if (!u) return false
  return isLocal(u) || downloadedSet.value.has(u) || isLocal(localUuidOf(u))
}
// 已下载的选中项数量（顶部「安装选中」按钮的可用性与计数）
const selectedDownloadedCount = computed(() => (selectedUuids.value || []).filter(isDownloadedUuid).length)
// 市场记录 uuid 归一：商店页条目本来就是市场 uuid；「我的插件」里的本地 uuid
// （如 plugin-tcpmon-0001）可通过市场记录的 sourceUuid 映射回对应的上架记录 uuid。
// 下载/重下必须用市场 uuid，否则 VulnService 一律 404（用户报障的「成功下载 0/7」）。
function marketUuidOf(uuid: string): string {
  // 商店页当前分页（plugins）与全量（allPlugins）都要查：只查全量时，
  // 若全量尚未加载完成，商店页的合法市场 uuid 会被误判为「不在商店」。
  const list = [...(allPlugins.value || []), ...(plugins.value || [])]
  const hit = list.find((p: any) => p.uuid === uuid)
  if (hit) return String(hit.uuid)
  const bySource = list.find((p: any) => String(p.sourceUuid || '') === uuid)
  return bySource ? String(bySource.uuid) : ''
}
function marketUuidsOf(uuids: string[]): string[] {
  const out: string[] = []
  for (const u of uuids) {
    const market = marketUuidOf(u)
    if (market && !out.includes(market)) out.push(market)
  }
  return out
}
// 已安装/启用状态：按安装 UUID 判断（installedSet 来自 getLoadedPlugins，键是 manifest.id）
function isInstalledItem(item: any): boolean {
  return installedSet.value.has(installUuidForUuid(item?.uuid))
}
function enabledStateOf(item: any): 'on' | 'off' | '' {
  const id = installUuidForUuid(item?.uuid)
  if (!id || !installedSet.value.has(id)) return ''
  return pluginEnabledMap[id] === false ? 'off' : 'on'
}
function onCardCtxMenu(e: MouseEvent, item: any): void {
  // ★ 2026-10-19（用户报障"插件商店页右键没反应/没有刷新、全选、下载选中、装/停/卸"）：
  // 右键**一律弹出菜单**，不再对未下载项提前 return（此前只弹一句提示，未下载插件等于没有菜单）；
  // 菜单条目按作用域状态显隐（未下载 → 下载 + 列表操作；已下载 → 追加安装/签名/分享；
  // 已安装 → 追加停用/卸载），未下载时在菜单内给一条说明而非拦在门外。
  signMenu.item = localMap.value[localUuidOf(item.uuid)] || {
    uuid: item.uuid,
    installUuid: pluginInstallUuid(item),
    sourceUuid: item.sourceUuid,
    name: langPick(item, 'name') || item.name || item.uuid,
  }
  signMenu.x = e.clientX
  signMenu.y = e.clientY
  signMenu.visible = true
  // 菜单条目随安装/启用状态增减，高度不固定：渲染后再测量并夹进视口
  // （2026-09-27 用户反馈：靠近窗口底部/右侧时菜单被裁掉一部分）
  nextTick(() => clampSignMenu())
}
// 列表空白处右键（2026-10-19）：作用域=勾选集合（无勾选则只剩列表级条目：刷新/全选/新建样本）。
// 卡片上的右键带 .stop，不会走到这里。
function onBlankCtxMenu(e: MouseEvent): void {
  signMenu.item = null
  signMenu.x = e.clientX
  signMenu.y = e.clientY
  signMenu.visible = true
  nextTick(() => clampSignMenu())
}

/** 把右键菜单夹进视口：优先以鼠标为基准上翻，其次夹紧，最后靠 max-height 滚动兜底 */
function clampSignMenu(): void {
  const el = document.querySelector('.ps-sign-menu') as HTMLElement | null
  if (!el) return
  const gap = 8
  const w = el.offsetWidth || 210
  const h = el.offsetHeight || 320
  const maxX = Math.max(gap, window.innerWidth - w - gap)
  const maxY = Math.max(gap, window.innerHeight - h - gap)
  signMenu.x = Math.min(Math.max(gap, signMenu.x), maxX)
  if (signMenu.y + h + gap <= window.innerHeight) {
    signMenu.y = Math.max(gap, signMenu.y)
  } else if (signMenu.y - h - gap >= 0) {
    signMenu.y = signMenu.y - h - gap // 下方放不下且上方放得下 → 上翻
  } else {
    signMenu.y = maxY // 上下都放不下 → 贴着视口底部，靠 max-height + 滚动显示全部条目
  }
}
// 右键菜单：一键签名 / 分享 / 安装等的作用域（2026-09-27）：
// 勾选集合非空 → **全部选中项一起执行**；否则 → 右键的那一个（保持单项直点习惯）。
// 批量执行时过程明细走底部状态条（tcpBus.emitMsgTips），弹窗只弹一条汇总——避免刷屏。
function ctxTargets(fallbackUuid?: string): string[] {
  const picked = (selectedUuids.value || []).filter(Boolean)
  if (picked.length) return Array.from(new Set(picked))
  return fallbackUuid ? [fallbackUuid] : []
}
// 已勾选数量（右键菜单头标注作用域，>0 时说明菜单功能将作用于全部选中项）
const ctxCount = computed(() => (selectedUuids.value || []).length)
// 右键作用域（勾选集合优先，否则右键的那一个）—— 各菜单项的显隐与批量操作都以它为准
const ctxScopeUuids = computed<string[]>(() => ctxTargets(signMenu.item?.uuid))
// 本地类操作（安装/签名/分享/复制/删除本地）显示条件：作用域里存在**已下载**的插件
const ctxScopeHasDownloaded = computed(() => ctxScopeUuids.value.some(isDownloadedUuid))
// 危险操作（停用/卸载）菜单项显示条件：作用域里存在**已安装**的插件（按安装 UUID 判断）
const ctxScopeHasInstalled = computed(() => ctxScopeUuids.value.some((u) => installedSet.value.has(installUuidForUuid(u))))
// 作用域里是否存在**商店记录**：只有市场 uuid 才能下载/重下（本地独有插件会 404）
const ctxScopeHasMarket = computed(() => ctxScopeUuids.value.some((u) => !!marketUuidOf(u)))
// 「停用|启用」的方向基准项：优先右键项（它已安装时），否则取作用域里第一个已安装项。
// 取值同时供菜单文案与动作使用——否则**空白处右键 + 勾选了已安装插件**时，
// 文案按"右键项（不存在）"显示「停用」、动作却可能执行「启用」，标签与结果对不上。
const ctxToggleTarget = computed<string>(() => {
  const itemUuid = installUuidForUuid(String(signMenu.item?.uuid || ''))
  if (itemUuid && installedSet.value.has(itemUuid)) return itemUuid
  return ctxScopeUuids.value.map(installUuidForUuid).find((u) => installedSet.value.has(u)) || itemUuid
})
// 当前停用 → 下一次点击是"启用"（取反），文案与动作共用这一个判定
const ctxToggleWillEnable = computed(() => pluginEnabledMap[ctxToggleTarget.value] === false)
// 作用域按条件收敛：勾选集合里常混着"该操作不适用"的项（如未下载却要签名、没装却要卸载），
// 直接全量下发会让控制器逐条报错、或弹出"成功 0 个"的假汇总 ⇒ 各操作只取适用子集。
function ctxTargetsWhere(pred: (uuid: string) => boolean): string[] {
  return ctxScopeUuids.value.filter(pred)
}
// 过程提示统一走底部状态条（不弹窗）：格式与主进程 MsgTips 观感一致（emoji + [标题] + 内容）
function statusTip(kind: 'success' | 'info' | 'error', title: string, text: string): void {
  const tag = kind === 'success' ? '✅' : kind === 'error' ? '❌' : 'ℹ️'
  tcpBus.emitMsgTips('', `${tag} [${title}] ${text}`, kind === 'error' ? 2 : 1)
}

// 右键菜单：刷新列表（= 顶部工具栏「刷新」：商店分页 + 在线全量 + 控制器本地清单）
function refreshCtx(): void {
  signMenu.visible = false
  refreshAll()
}
// 右键菜单：全选 / 取消全选（与顶部工具栏同一份逻辑：商店页跨页全选、我的插件页选当前列表）
function toggleSelectAllCtx(): void {
  signMenu.visible = false
  toggleSelectAll()
}
// 右键菜单：下载（作用域=勾选集合，否则右键的那一个；已下载项再下即更新）
function downloadCtx(): void {
  signMenu.visible = false
  const targets = marketUuidsOf(ctxTargets(signMenu.item?.uuid))
  if (!targets.length) {
    $alert.warning(t('PluginStore.Alert.DownloadFailed'), t('PluginStore.Hint.NoMarketRecord'))
    return
  }
  const result = { CommandA: 'DownloadPluginMarket', Data: { uuids: targets, sources: downloadSourcesFor(targets) } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  statusTip('info', t('PluginStore.Label.Download'), t('PluginStore.Hint.DownloadSubmitted', { n: targets.length }))
}
// 下载请求附带「记录 UUID → 源 UUID」映射：服务端响应头缺失（旧版服务端）时控制器仍能
// 把安装身份固定成源 UUID，避免本地上传的插件被装成第二份。
function downloadSourcesFor(records: string[]): Record<string, string> {
  const sources: Record<string, string> = {}
  for (const record of records) {
    const src = pluginInstallUuid(findPluginItem(record))
    if (src && src !== record) sources[record] = src
  }
  return sources
}
// 右键菜单：一键签名（作用域=勾选集合中的**已下载**项；控制器 SignPluginLocal 原生支持 uuids 数组）
function signOne(): void {
  const targets = ctxTargetsWhere(isDownloadedUuid)
  if (!targets.length) return
  signMenu.visible = false
  const result = { CommandA: 'SignPluginLocal', Data: { uuids: targets } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  statusTip('info', t('PluginStore.Action.OneClickSign'), t('PluginStore.Hint.SignSubmitted', { n: targets.length }))
}
function refreshLocal(): void {
  signMenu.visible = false
  loadLocal()
}
// 右键菜单：分享到插件商店（免费 vip=0 / VIP vip=1，按 TestSecVulnService 标准格式打包上传）
// 2026-09-27：作用域改为勾选集合（SharePluginToMarket 原生支持 uuids 数组），结果见 ShareResult 回包
// 2026-10-19：只取已下载项——未下载的本地目录不存在，逐条报"本地插件目录不存在（可能未下载）"
function shareOne(vip: number): void {
  const targets = ctxTargetsWhere(isDownloadedUuid)
  if (!targets.length) return
  signMenu.visible = false
  const result = { CommandA: 'SharePluginToMarket', Data: { uuids: targets, vip } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  statusTip('info', t('PluginStore.Label.Share'), t('PluginStore.Hint.ShareSubmitted', { n: targets.length }))
}
// 复制本地插件：控制器复制整目录并生成新 UUID
function copyPlugin(): void {
  const uuid = signMenu.item?.uuid
  if (!uuid) return
  signMenu.visible = false
  const result = { CommandA: 'CopyPluginLocal', Data: { uuid } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
// 签名后待安装队列（2026-11-07）：「签名并安装」两步走的中间态——
// 先下发 SignPluginLocal，回包（SignPluginLocalResult）里逐条成功的 uuid 继续安装。
const pendingSignInstall = ref<string[]>([])
// 安装到 GUI / 各端（2026-09-26 插件化改造）：请求控制器把本地插件**最新整包**推过来（PluginPackageGui
// 通道 → 保存 package.zip → pluginInstallGui 解压安装）。开发者改完源码再点一次即覆盖更新验证。
// 2026-09-27：作用域改为勾选集合（InstallPlugin 的 uuids 本就是数组）；过程提示进状态条，
// 最终结果由 PluginPackageGui 接收处聚合为一条弹窗（成功或失败）。
// 2026-11-02：抽出 installUuids，供右键菜单 / 卡片按钮 / 详情面板 / 顶部「安装选中」共用。
// 2026-11-07：签名门禁——未签名/签名错误的插件按设计不允许直接安装（防止恶意插件被
// 直接加载），先弹确认「签名并安装」：控制器用本机密钥签名（覆盖旧签名）成功后自动继续安装。
function installUuids(targets: string[]): void {
  if (!targets.length) return
  // 纯 GUI 插件（installTargets 只声明 gui）没有 Controller/scan 的 build/*.wasm，
  // 签名对它无意义（2026-11-12，用户报障全选一键签名报"未找到 build/*.wasm"）：
  // 不进「签名并安装」门禁，直接走安装（控制器侧 SignPluginLocal 也会兜底跳过）。
  const guiOnly = (u: string): boolean => {
    const it = findPluginItem(u)
    return !!it && isGuiOnly(it)
  }
  const needSign = targets.filter((u) => {
    if (guiOnly(u)) return false
    const s = signStateOfUuid(u)
    return s === 'none' || s === 'mismatch'
  })
  if (!needSign.length) {
    doInstallUuids(targets)
    return
  }
  const ready = targets.filter((u) => !needSign.includes(u))
  const mismatchCount = needSign.filter((u) => signStateOfUuid(u) === 'mismatch').length
  $alert.confirm(
      t('PluginStore.Alert.SignGateTitle'),
      t('PluginStore.Alert.SignGateBody', { unsigned: needSign.length - mismatchCount, mismatch: mismatchCount }),
      { confirmText: t('PluginStore.Action.SignAndInstall'), cancelText: t('common.cancel'), type: 'warning' },
  ).then((ok) => {
    if (!ok) return
    pendingSignInstall.value = needSign
    if (ready.length) doInstallUuids(ready)
    const result = { CommandA: 'SignPluginLocal', Data: { uuids: needSign } }
    window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
    statusTip('info', t('PluginStore.Action.OneClickSign'), t('PluginStore.Hint.SignSubmitted', { n: needSign.length }))
  })
}
// 实际下发安装（InstallPlugin；签名就绪的插件走这里）
function doInstallUuids(targets: string[]): void {
  // InstallPlugin（2026-09-26）：控制器按 info.yaml installTargets 自动分发——
  // gui=推本机解压安装；scan/aiagent=按版本门禁逐端下发。重装即全端更新。
  // 2026-11-02 方案 B：installUuids 把商店记录 UUID → 源 UUID 的映射一并给控制器，
  // 让旧版按记录 UUID 落盘的缓存也能就地归位，安装/分发统一用源 UUID。
  const installUuidsMap: Record<string, string> = {}
  for (const u of targets) {
    const inst = installUuidForUuid(u)
    if (inst && inst !== u) installUuidsMap[u] = inst
  }
  const result = { CommandA: 'InstallPlugin', Data: { uuids: [...targets], installUuids: installUuidsMap } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  statusTip('info', t('PluginStore.Action.InstallToGui'), t('PluginStore.Hint.Installing'))
}
function installToGui(uuid?: string): void {
  signMenu.visible = false
  // 只装已下载项：控制器 InstallPlugin 要读本地插件目录打包，未下载的会被逐条拒绝
  installUuids(ctxTargetsWhere(isDownloadedUuid))
}
// 顶部「安装选中」：只取选中集合里的已下载项
function installSelected(): void {
  const targets = (selectedUuids.value || []).filter(isDownloadedUuid)
  if (!targets.length) {
    $alert.warning(t('PluginStore.Action.InstallToGui'), t('PluginStore.Hint.NotDownloadedNoCtxMenu'))
    return
  }
  installUuids(targets)
}
// 卡片/详情面板的「安装」按钮：安装单个插件（已下载才显示）
function installOne(item: any): void {
  const uuid = String(item?.uuid || '')
  if (!uuid) return
  if (!isDownloadedUuid(uuid)) {
    $alert.warning(t('PluginStore.Action.InstallToGui'), t('PluginStore.Hint.NotDownloadedNoCtxMenu'))
    return
  }
  installUuids([uuid])
}
// 卸载：删除 GUI 本地安装副本（控制器目录不动，可随时重新安装）
// 2026-09-27：作用域改为勾选集合，逐个卸载后只弹**一条**汇总（不再每个插件弹一次）
async function uninstallFromGui(uuid?: string): Promise<void> {
  signMenu.visible = false
  // 只卸载**已安装**项（没装的会静默"成功"，把汇总数字灌水成假结果）；
  // 卸载目标用安装 UUID（GUI 安装目录/manifest id），不是商店记录 UUID。
  const targets = Array.from(new Set(
      ctxTargetsWhere((u) => installedSet.value.has(installUuidForUuid(u))).map((u) => installUuidForUuid(u)),
  ))
  if (!targets.length) return
  const results = await Promise.allSettled(targets.map((u) => window.api?.pluginUninstallGui(u)))
  refreshInstalled()
  const ok = results.filter((r) => r.status === 'fulfilled').length
  const fail = results.length - ok
  const text = t('PluginStore.Hint.UninstallBatch', { ok, fail })
  if (fail > 0) $alert.warning(t('PluginStore.Action.Uninstall'), text)
  else $alert.success(t('PluginStore.Action.Uninstall'), text)
}

// 停用/启用插件（2026-09-26）：pluginHost 的 localStorage 停用表（与「插件管理」面板同一机制）。
// 停用后插件页签/iframe 不再加载；广播 window 事件让 App.vue 刷新插件页签与静态挂载入口。
// 2026-09-27：作用域改为勾选集合——方向取右键项当前状态的取反并**统一应用**到全部选中项；
// 刷新事件只广播一次（App.vue 的 handler 会整表刷新，逐个广播会重复整表重建）。
// 2026-10-19：方向基准改走 ctxToggleTarget（与菜单文案同一来源），空白处右键时不再是"无 uuid 直接返回"。
function togglePluginEnabled(): void {
  signMenu.visible = false
  // 只作用于已安装项：没装的写停用表没有意义（既不影响加载，也不是用户点"停用"想表达的意思）
  const targets = Array.from(new Set(
      ctxTargetsWhere((u) => installedSet.value.has(installUuidForUuid(u))).map((u) => installUuidForUuid(u)),
  ))
  if (!targets.length) return
  const uuid = ctxToggleTarget.value
  const next = pluginEnabledMap[uuid] === false // 当前停用 → 启用
  let on = 0
  let off = 0
  for (const u of targets) {
    setPluginEnabled(u, next)
    pluginEnabledMap[u] = next
    next ? on++ : off++
  }
  window.dispatchEvent(new CustomEvent('tss-plugin-enabled-changed', { detail: { uuid, enabled: next } }))
  const text = t('PluginStore.Hint.ToggleBatch', { on, off })
  if (next) $alert.success(t('common.enabled'), text)
  else $alert.success(t('common.deactivate'), text)
}
// 删除控制器本地插件（整目录 + 分发记录 + **各端已分发副本**）
// 2026-09-27：① 确认框改用内置 $alert.confirm（原 window.confirm 是系统原生样式，
//   观感/主题与程序其余部分不一致）；② 控制器侧会同步通知在线扫描节点/AiAgent 删除
//   副本，离线端在其上线对账时自动补删（结果见 DeletePluginLocalResult 回包）；
//   ③ 作用域改为勾选集合——**确认框只弹一次**（列出选中摘要），控制器逐个执行，
//   回包在 DeletePluginLocalResult 处聚合为一条汇总弹窗。
async function deleteLocal(): Promise<void> {
  // 只取已下载项：控制器删除的是本地插件目录，未下载的本来就没有目录可删
  const targets = ctxTargetsWhere(isDownloadedUuid)
  if (!targets.length) return
  const names = targets.map((u) => localMap.value[u]?.name || u)
  const summary = names.slice(0, 5).join(', ') + (names.length > 5 ? '…' : '')
  signMenu.visible = false
  const ok = await $alert.confirm(
      t('PluginStore.Action.DeleteLocal'),
      `${t('PluginStore.Hint.SelectedCount', { n: targets.length })}\n${summary}\n${t('PluginStore.Hint.DeleteLocalConfirm')}`,
      { confirmText: t('common.delete'), cancelText: t('common.cancel'), type: 'warning' },
  )
  if (!ok) return
  // 控制器 DeletePluginLocal 的 Data 是单个 uuid：批量=逐条下发，回包聚合后统一提示
  for (const u of targets) {
    const result = { CommandA: 'DeletePluginLocal', Data: { uuid: u } }
    window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  }
}
// 创建默认插件样本：自动生成插件基础结构（GUI/控制器/扫描节点三目标）
function createSample(): void {
  signMenu.visible = false
  const result = { CommandA: 'CreatePluginSample', Data: {} }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
// 点击菜单外部 / 打开新菜单时关闭
function onSignMenuOutside(e: MouseEvent): void {
  const el = document.querySelector('.ps-sign-menu')
  if (el && el.contains(e.target as Node)) return
  signMenu.visible = false
}
watch(() => signMenu.visible, (v) => {
  if (v) document.addEventListener('mousedown', onSignMenuOutside)
  else document.removeEventListener('mousedown', onSignMenuOutside)
})

// 统计条：总数/已下载/未下载（基于全量列表与本地已下载集合）
const stats = computed(() => {
  const t = allPlugins.value.length || total.value
  const downloaded = allPlugins.value.filter((p: any) => downloadedSet.value.has(p.uuid) || p.downloaded === true).length
  return { total: t, downloaded, notDownloaded: Math.max(0, t - downloaded), installed: installedSet.value.size }
})

// 介绍弹窗多语言字段（按当前程序语言）
const detailTitle = computed(() => langPick(detailPlugin.value, 'name') || detailPlugin.value?.name || detailPlugin.value?.uuid || '')
const detailDescription = computed(() => langPick(detailPlugin.value, 'description') || detailPlugin.value?.description || '')
// 详情介绍编辑（MdEditorPane，2026-09-26）：打开弹窗时从 details[当前语言] 初始化
const detailDraftMd = ref('')
const savingDetailsMd = ref(false)
watch(detailPlugin, (dp) => {
  const details = dp?.details || {}
  detailDraftMd.value = details[locale.value] || details.cn || langPick(dp, 'description') || ''
})
async function uploadDetailImage(file: File): Promise<string> {
  const buf = new Uint8Array(await file.arrayBuffer())
  let bin = ''
  for (let i = 0; i < buf.length; i += 0x8000) bin += String.fromCharCode(...buf.subarray(i, i + 0x8000))
  const ext = (file.name.match(/\.(png|jpg|jpeg|gif|webp|svg)$/i) || ['.png'])[0].toLowerCase()
  const safeName = 'img-' + Date.now() + ext
  const result = { CommandA: 'UploadPluginImage', Data: { uuid: detailPlugin.value?.uuid || '', name: safeName, base64: btoa(bin) } }
  await window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  // 图片随 GUI 安装目录分发，tss-plugin:// 必须用安装身份（源 UUID），不能用商店记录 UUID
  return 'tss-plugin://' + pluginInstallUuid(detailPlugin.value) + '/images/' + safeName
}
function saveDetailsMd(): void {
  if (!detailPlugin.value?.uuid || savingDetailsMd.value) return
  savingDetailsMd.value = true
  const result = { CommandA: 'SavePluginDetails', Data: { uuid: detailPlugin.value.uuid, lang: locale.value, markdown: detailDraftMd.value } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  setTimeout(() => { savingDetailsMd.value = false }, 600)
}
// 详情页图文（2026-09-26）：info.yaml details[当前语言] Markdown 渲染；图片引用 tss-plugin://<uuid>/…
const detailRich = computed(() => {
  const dp = detailPlugin.value
  if (!dp) return ''
  const details = dp.details || {}
  const md = details[locale.value] || details.cn || Object.values(details)[0] || ''
  if (!md) return ''
  try {
    return renderMarkdown(String(md).replace(/\{uuid\}/g, pluginInstallUuid(dp)))
  } catch { return '' }
})
const detailVulnDesc = computed(() => langPickVuln(detailPlugin.value, 'description') || detailPlugin.value?.vulnDescription || '')
const detailTargets = computed(() => targetsOf(detailPlugin.value).map((t: string) => targetLabel(t)).join(' / ') || '-')

// 多语言取值：languages JSON → 当前语言 → cn → 第一个可用
// 2026-09-29 兼容归一化：控制器旧版 pluginLocalItem.Languages 的值是 JSON **字符串**
//（stringify 后塞进 map），`langs[lang]` 取到的是字符串本身、`.name` 为 undefined →
// 回退写死中文的 item.name —— 英文界面「我的插件」本地独有插件（新建样本/本地自建）恒显示
// 中文名的根因。新版控制器直接输出对象；这里对两种格式统一归一化（值是字符串再 parse 一层）。
function langBlockOf(item: any): Record<string, any> {
  const langs = safeJson(item?.languages, {})
  const out: Record<string, any> = {}
  for (const [k, v] of Object.entries(langs || {})) {
    const parsed = safeJson(v, v)
    out[k] = parsed && typeof parsed === 'object' ? parsed : {}
  }
  return out
}
function langPick(item: any, field: string): string {
  const langs = langBlockOf(item)
  const pick = langs[locale.value] || langs.cn || Object.values(langs)[0] || {}
  return pick[field] || ''
}
function langPickVuln(item: any, field: string): string {
  const langs = langBlockOf(item)
  const pick = langs[locale.value] || langs.cn || Object.values(langs)[0] || {}
  return pick?.vuln?.[field] || ''
}
function safeJson(raw: any, fallback: any): any {
  if (!raw) return fallback
  if (typeof raw !== 'string') return raw
  try { return JSON.parse(raw) } catch { return fallback }
}
function targetsOf(item: any): string[] { return safeJson(item?.installTargets, []) }
function targetLabel(targetKey: string): string { return ({ gui: 'GUI', ctl: t('common.controller'), controller: t('common.controller'), scan: t('ScanSetting.Page.ScanNode') } as any)[targetKey] || targetKey }

// ===== 数据加载 =====
function load(reset = false) {
  if (reset) page.value = 1
  loading.value = true
  const result = { CommandA: 'GetPluginMarketList', Data: { page: page.value, pageSize, keyword: keyword.value.trim() } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
function loadAll() {
  const result = { CommandA: 'GetPluginMarketList', Data: { page: 1, pageSize: 0, keyword: '', all: true } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
function loadLocal() {
  const result = { CommandA: 'GetPluginLocalList', Data: {} }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
function refreshAll() { load(true); loadAll(); loadLocal() }
// GUI 启动 / 进入商店 / 下载完成后：上报**插件目录内容指纹表**，让控制器补发缺失/陈旧的
// 并回报应清理的幽灵（2026-09-28 改口径：原来上报"已加载插件清单"，插件页加载失败时
// 该插件不在清单里，控制器只会反复重推、也发现不了陈旧副本；指纹与加载结果无关）。
async function syncGuiParts() {
  let hashes: Record<string, string> = {}
  try {
    hashes = (await window.api?.pluginFingerprints?.()) || {}
  } catch { /* 采集失败按空表上报（控制器保守跳过，不会误删） */ }
  const result = { CommandA: 'SyncPluginGuiParts', Data: { guiHashes: hashes } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
function goPage(p: number) { page.value = p; load() }
function onSearch() { load(true) }

// ===== 选择与批量操作 =====
function toggleSelect(item: any) {
  const idx = selectedUuids.value.indexOf(item.uuid)
  if (idx >= 0) selectedUuids.value.splice(idx, 1)
  else selectedUuids.value.push(item.uuid)
}
// 跨页全选：一次全选全部在线插件（A 方案），已选集合跨页保持
function toggleSelectAll() {
  // 作用域与 allSelected 同口径：商店页跨页全选全部在线插件；我的插件页选当前显示列表
  const scope = activeTab.value === 'mine' ? displayPlugins.value : allPlugins.value
  if (allSelected.value) { selectedUuids.value = []; return }
  selectedUuids.value = scope.map((p: any) => p.uuid)
}
function downloadSelected() {
  if (!selectedUuids.value.length) return
  // 只需市场 uuid：本地 uuid（我的插件/本地独有）会 404，先归一化
  const targets = marketUuidsOf([...selectedUuids.value])
  if (!targets.length) {
    $alert.warning(t('PluginStore.Alert.DownloadFailed'), t('PluginStore.Hint.NoMarketRecord'))
    return
  }
  const result = { CommandA: 'DownloadPluginMarket', Data: { uuids: targets, sources: downloadSourcesFor(targets) } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
function downloadOne(item: any) {
  const market = marketUuidOf(String(item?.uuid || '')) || String(item?.uuid || '')
  if (!market) return
  const sources: Record<string, string> = {}
  const src = pluginInstallUuid(item)
  if (src && src !== market) sources[market] = src
  const result = { CommandA: 'DownloadPluginMarket', Data: { uuids: [market], sources } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
function shareSelected() {
  if (!selectedUuids.value.length) return
  const result = { CommandA: 'SharePluginToMarket', Data: { uuids: [...selectedUuids.value] } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

// ===== 详情与编辑 =====
// 插件详情：已下载 → 切到「插件编辑」（插件详情：介绍+配置）；未下载 → 介绍弹窗
function openDetail(item: any) {
  // 2026-09-26：详情按钮一律弹详情窗（图文介绍），编辑走双击/编辑按钮
  detailPlugin.value = item
}
// 单击卡片：右侧详情面板展示该插件（2026-09-28 左右分栏；不落勾，勾选由勾选框单独触发）
function previewPlugin(item: any) {
  previewUuid.value = item?.uuid || ''
}
// 点击已下载插件 / 「插件详情」按钮：切到「源码编辑」tab（2026-09-26 大整合：基本信息/详情页/配置已并入源码编辑左侧栏）
function openEditor(item: any) {
  detailPlugin.value = null
  editingPlugin.value = { ...item, downloaded: isDownloadedUuid(item.uuid) }
  activeTab.value = 'source'
}
// 「编辑」按钮：直接进入「源码编辑」tab
function openSource(item: any) {
  detailPlugin.value = null
  editingPlugin.value = { ...item, downloaded: isDownloadedUuid(item.uuid) }
  activeTab.value = 'source'
}

// ===== TCP 监听 =====
const subscriptions: Array<{ channel: string; fn: (...a: any[]) => void }> = []
function on(channel: string, fn: (...a: any[]) => void) { tcpBus.on(channel, fn); subscriptions.push({ channel, fn }) }
function decodeData(data: any): string {
  if (data == null) return ''
  if (typeof data === 'string') return data
  if (data instanceof Uint8Array) return new TextDecoder().decode(data)
  if (Array.isArray(data)) return new TextDecoder().decode(new Uint8Array(data))
  return String(data)
}
function parseMsg<T>(data: any): T | null { try { return JSON.parse(decodeData(data)) } catch { return null } }

on('GetPluginMarketListResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'GetPluginMarketListResult') return
  const d = msg.Data || msg
  loading.value = false
  if (!d.success) {
    // 内网部署拦截：第一个提示弹窗，其余模块只写 info 日志（见 platformError.ts）
    platformError(t('PluginStore.Alert.ListLoadFailed'), d, t('common.unknownReason'), 4000)
    return
  }
  if (d.all) {
    // 全量结果：更新我的插件数据 + 同步 downloaded 状态
    allPlugins.value = Array.isArray(d.data) ? d.data : []
    total.value = Number(d.total) || allPlugins.value.length
  } else {
    plugins.value = Array.isArray(d.data) ? d.data : []
    total.value = Number(d.total) || 0
    page.value = Number(d.page) || 1
  }
  // 已下载集合兜底：把服务端标记也并入本地集合
  for (const p of Array.isArray(d.data) ? d.data : []) {
    if (p.downloaded && !localUuids.value.includes(p.uuid)) localUuids.value.push(p.uuid)
  }
})
on('GetPluginLocalListResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'GetPluginLocalListResult') return
  const d = msg.Data || msg
  if (d.success && Array.isArray(d.uuids)) localUuids.value = d.uuids
  if (d.success && Array.isArray(d.items)) localItems.value = d.items
})
on('SignPluginLocalResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'SignPluginLocalResult') return
  const d = msg.Data || msg
  // 「签名并安装」续链（2026-11-07）：回包 results[] 逐条给出签名结果，
  // 成功的继续安装；失败的不再安装（原因已在上面的汇总弹窗/这里展示）。
  if (pendingSignInstall.value.length) {
    const pending = pendingSignInstall.value.splice(0)
    const results: any[] = Array.isArray(d.results) ? d.results : []
    const okUuids = results.filter((r: any) => r && r.success === true).map((r: any) => String(r.uuid))
    const toInstall = pending.filter((u) => okUuids.includes(installUuidForUuid(u)) || okUuids.includes(u))
    if (toInstall.length) doInstallUuids(toInstall)
  }
  if (d.success) {
    $alert.success(t('PluginStore.Action.OneClickSign'), d.message || t('PluginStore.Hint.SignOk', { n: Number(d.signed) || 0 }))
  } else {
    $alert.error(t('PluginStore.Action.OneClickSign'), (d.errors && d.errors.join('；')) || d.error || t('VulnWasm.Status.SignFailed'))
  }
  // 刷新本地签名状态（controller 已重载 wasm 插件）
  loadLocal()
})
on('DownloadPluginMarketResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'DownloadPluginMarketResult') return
  const d = msg.Data || msg
  if (d.needLogin) { $alert.error(t('PluginStore.Alert.LoginRequired'), t('PluginStore.Alert.LoginToDownload')); return }
  const ok = Number(d.successCount) || 0
  const total = Number(d.total) || 0
  // ★ 2026-11-02（用户报障）：控制器已逐条返回 results（uuid + error），此前 GUI 只显示
  // 「✅ 成功下载 0/7」把失败原因整个丢掉，用户既不知道错在哪，也误以为已经装好。
  // 现在：全部成功才弹绿色；部分/零成功弹警告/错误，并把逐条原因拼进消息。
  if (d.success && ok > 0 && ok === total) {
    $alert.success(t('PluginStore.Label.Download'), t('PluginStore.Hint.DownloadOk', { ok, total }))
  } else {
    const failed: any[] = Array.isArray(d.results) ? d.results.filter((r: any) => r && r.success === false) : []
    const details = failed
        .map((r: any) => `${r.uuid || '?'}: ${r.error || t('common.unknownReason')}`)
        .join('\n')
    const base = total > 0 ? t('PluginStore.Hint.DownloadOk', { ok, total }) : (d.error || t('common.unknownReason'))
    const text = details ? `${base}\n${t('PluginStore.Hint.DownloadErrorDetail', { details })}` : base
    if (ok > 0) $alert.warning(t('PluginStore.Alert.DownloadFailed'), text)
    else $alert.error(t('PluginStore.Alert.DownloadFailed'), text)
  }
  // 有成功项才刷新：会重建已下载集合/统计并补发 gui 部分
  if (ok > 0) { loadLocal(); loadAll(); syncGuiParts() }
})
// 安装接收聚合（2026-09-27）：勾选批量安装时 PluginPackageGui **每个插件一条**回包，
// 逐条弹窗会刷屏——每条明细写底部状态条，成功结果按 900ms 窗口**聚合为一条弹窗**（失败即时弹）。
const installReceived: string[] = []
let installReceiveTimer: ReturnType<typeof setTimeout> | null = null
function bufferInstallReceived(name: string): void {
  installReceived.push(name)
  if (installReceiveTimer) clearTimeout(installReceiveTimer)
  installReceiveTimer = setTimeout(() => {
    const names = installReceived.splice(0)
    installReceiveTimer = null
    if (!names.length) return
    const summary = names.slice(0, 5).join(', ') + (names.length > 5 ? '…' : '')
    $alert.success(t('PluginStore.Label.Receive'), t('PluginStore.Hint.InstalledBatch', { n: names.length, names: summary }))
  }, 900)
}
on('PluginPackageGui', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  // 控制器把插件包（zip base64）推给 GUI：保存到 GuiConfig/plugins/<安装UUID>/package.zip
  const msg = parseMsg<any>(data)
  if (!msg) return
  const d = msg.Data || msg
  // 2026-11-02 方案 B：安装身份 = installUuid（源 UUID）。旧版控制器只发 uuid，回退即可。
  // 绝不能用商店记录 UUID 落安装目录，否则本地上传过的插件会多出第二个「一模一样」的插件。
  const installUuid = String(d.installUuid || d.uuid || '')
  const b64 = d.zipBase64 || ''
  if (!installUuid || !b64) return
  // 2026-11-07：zip 落盘收编到主进程（plugin:install-gui 可选 zipBase64 参数）——
  // 此前渲染层用 getAppPath() 自算保存路径、主进程用自身根目录读，两处不一致时
  // 安装永远「未找到插件包」；且旧保存通道失败只返回标记不抛错，
  // 旧链路保存失败也会继续安装。现在保存与读取同一处、失败直接走 catch 弹错。
  window.api?.pluginInstallGui(installUuid, b64).then((r: any) => {
    refreshInstalled()
    // 明细进底部状态条；最终结果聚合成一条弹窗（bufferInstallReceived）
    statusTip('success', t('PluginStore.Label.Receive'), `${r?.name || installUuid}`)
    bufferInstallReceived(String(r?.name || installUuid))
  }).catch((e: any) => {
    $alert.error(t('PluginStore.Label.Receive'), e?.message || t('common.saveFailed'))
  })
})
on('InstallPluginResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'InstallPluginResult') return
  const d = msg.Data || msg
  if (d.success) {
    // 2026-09-27：推送成功只是**过程**信息（最终结果以接收安装的聚合弹窗为准），进底部状态条
    statusTip('success', t('PluginStore.Action.InstallToGui'), t('PluginStore.Hint.PushedToGui', { n: Number(d.sent) || 0 }))
  } else {
    $alert.error(t('PluginStore.Action.InstallToGui'), (d.failed && d.failed.join('；')) || t('common.unknownReason'))
  }
})
on('SharePluginToMarketResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'SharePluginToMarketResult') return
  const d = msg.Data || msg
  if (d.needLogin) { $alert.error(t('PluginStore.Alert.LoginRequired'), t('PluginStore.Alert.LoginToShare')); return }
  if (d.success) {
    $alert.success(t('PluginStore.Label.Share'), d.message || t('PluginStore.Status.SubmittedForReview'))
    return
  }
  // ★ 失败时必须把控制器汇总的**逐条原因**（errors = ["<uuid>: 原因", …]）显示出来。
  // 2026-10-12 实测：7 个插件全部失败时，界面只回显那句"提交插件成功待审核…（成功 0，失败 7）"，
  // 明细被整个丢掉 ⇒ 用户完全不知道错在哪（真实原因是包体超上限被截断、
  // 以及本地源码目录名为 source/ wasmsrc/ 而商店契约要求 src/）。
  const reasons: string[] = Array.isArray(d.errors) ? d.errors.filter(Boolean) : []
  const detail = reasons.length ? reasons.join('；') : (d.error || d.message || t('VulnList.Alert.ShareFailed'))
  const head = d.message ? String(d.message) + '：' : ''
  $alert.error(t('PluginStore.Label.Share'), head + detail)
})
on('CopyPluginLocalResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'CopyPluginLocalResult') return
  const d = msg.Data || msg
  if (d.success) { $alert.success(t('PluginStore.Action.CopyPluginShort'), d.message || t('PluginStore.Hint.NewPluginId', { uuid: d.uuid })) }
  else $alert.error(t('PluginStore.Alert.CopyFailed'), d.error || t('common.unknownReason'))
  loadLocal(); loadAll()
})
on('CreatePluginSampleResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'CreatePluginSampleResult') return
  const d = msg.Data || msg
  if (d.success) { $alert.success(t('PluginStore.Action.CreateSample'), d.message || t('PluginStore.Hint.NewPluginId', { uuid: d.uuid })) }
  else $alert.error(t('PluginStore.Alert.CreateSampleFailed'), d.error || t('common.unknownReason'))
  loadLocal(); loadAll()
})
// 删除本地插件结果（2026-09-27 新增：此前无回包处理 ⇒ 删完界面没有任何反馈）
// 控制器回包携带已通知的 scan/aiagent 数量；当时离线的端由上线对账自动补删。
// 2026-09-27 批量化：批量删除逐个回包——失败仍即时弹出；成功结果聚合为**一条**汇总弹窗
// （scan/ai 通知数为各条之和，复用既有 DeletedSync 键，无新增语言键）。
let deleteBatchTimer: ReturnType<typeof setTimeout> | null = null
let deleteBatchScan = 0
let deleteBatchAi = 0
on('DeletePluginLocalResult', async (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'DeletePluginLocalResult') return
  const d = msg.Data || msg
  if (!d.success) {
    $alert.error(t('PluginStore.Action.DeleteLocal'), d.error || t('common.unknownReason'))
    return
  }
  const targetUuid = String(d.uuid || '')
  // 控制器本地副本与各端副本都已删；若 GUI 自己也装了该插件，一并清掉 GUI 安装副本——
  // 否则该插件从「我的插件」列表消失后，其 GUI 副本再没有任何卸载入口（只能重装覆盖）。
  // 控制器本地副本与各端副本都已删；若 GUI 自己也装了该插件，一并清掉 GUI 安装副本——
  // 否则该插件从「我的插件」列表消失后，其 GUI 副本再没有任何卸载入口（只能重装覆盖）。
  // 安装目录按安装 UUID（源 UUID），不是商店记录 UUID。
  const installId = targetUuid ? installUuidForUuid(targetUuid) : ''
  if (installId && installedSet.value.has(installId)) {
    try { await window.api?.pluginUninstallGui(installId) } catch { /* 忽略：下面会重新读取真实状态 */ }
  }
  refreshInstalled(); loadLocal(); loadAll()
  deleteBatchScan += Number(d.scan) || 0
  deleteBatchAi += Number(d.ai) || 0
  // 聚合：600ms 内到齐的回包合并为一条汇总弹窗
  if (deleteBatchTimer) clearTimeout(deleteBatchTimer)
  deleteBatchTimer = setTimeout(() => {
    deleteBatchTimer = null
    $alert.success(
        t('PluginStore.Action.DeleteLocal'),
        t('PluginStore.Hint.DeletedSync', { scan: deleteBatchScan, ai: deleteBatchAi }),
    )
    deleteBatchScan = 0
    deleteBatchAi = 0
  }, 600)
})

// ===== 生命周期 =====
onMounted(() => {
  refreshAll(); syncGuiParts()
  refreshInstalled()
  // 插件清单是异步加载的（loadPlugins 完成晚于本面板挂载时，靠此事件补刷新）
  window.addEventListener('tss-plugins-loaded', refreshInstalled)
  // 安装/卸载完成（主进程事件）→ 刷新已安装集合（App.vue 另会重载插件页签）
  window.api?.onPluginInstalled?.(() => refreshInstalled())
  window.api?.onPluginUninstalled?.(() => refreshInstalled())
})
onUnmounted(() => {
  subscriptions.forEach(s => tcpBus.off(s.channel, s.fn))
  document.removeEventListener('mousedown', onSignMenuOutside)
  window.removeEventListener('tss-plugins-loaded', refreshInstalled)
  // 分割条拖拽中途卸载的兜底：全局监听必须摘掉（否则鼠标状态卡在 col-resize）
  window.removeEventListener('mousemove', onSplitMove)
  window.removeEventListener('mouseup', endSplitDrag)
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
})
</script>
