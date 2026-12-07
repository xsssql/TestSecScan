<!-- NewWebTask.vue - 主组件（重构后：各面板拆分为独立子组件） -->
<template>
  <div class="task-container">
    <!-- 编辑模式提示 -->

    <div v-if="editTaskData" class="edit-mode-banner">
      <span class="banner-icon">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
      </span>
      <span class="banner-text">{{ $t('NewWebTask.EditingTaskLabel') }} {{ editTaskData?.taskName }} {{ editTaskData?.TaskIde }}</span>
    </div>

    <!-- 编辑任务：此前识别的站点指纹画像（2026-10-24）。URL 加载完成后按域名查控制器缓存画像，
         链路展示 WordPress › PHP › Nginx 式技术栈；无缓存时整卡隐藏。
         2026-11-22 样式美化 + 行 key 加固（Domain 可能为空的兜底）+ 空态提示扫描后自动更新。 -->
    <div v-if="editTaskData && (editProfilesLoading || editProfiles.length)" class="edit-finger-card">
      <div class="edit-finger-head">
        <span class="edit-finger-title">
          <svg class="edit-finger-icon" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><polyline points="9 11 12 14 15 11"/></svg>
          {{ $t('NewWebTask.FingerProfileCard') }}
          <span class="edit-finger-count">{{ editProfiles.length }}</span>
        </span>
        <span v-if="editProfilesLoading" class="edit-finger-loading"><span class="edit-finger-spinner" aria-hidden="true"></span>{{ $t('NewWebTask.FingerProfileLoading') }}</span>
        <button v-else class="finger-refresh-btn" :title="$t('Fingerprint.Common.Refresh')" @click="loadEditTaskProfiles">⟳</button>
      </div>
      <div v-if="editProfilesTruncated" class="edit-finger-truncated">{{ $t('NewWebTask.FingerProfileTruncated', { n: 50 }) }}</div>
      <div class="edit-finger-list">
        <div v-for="(p, pi) in editProfiles" :key="String(p.Domain || '') + '-' + pi" class="edit-finger-row">
          <span class="edit-finger-domain" :title="p.Domain">{{ p.Domain || '-' }}</span>
          <span class="edit-finger-state" :class="p.HasData ? 'is-ok' : 'is-empty'">
            {{ p.HasData ? $t('NewWebTask.FingerProfileOk') : $t('NewWebTask.FingerProfileEmpty') }}
          </span>
          <FingerChainView v-if="p.HasData" class="edit-finger-chain" :main="p.MainChain" :badges="p.Badges"
            compact :empty-text="$t('NewWebTask.FingerProfileEmpty')" />
          <span v-else class="edit-finger-empty">{{ $t('NewWebTask.FingerProfileHint') }}</span>
        </div>
      </div>
    </div>

    <!-- 编辑任务：扫描URL加载进度（2026-10-22）。控制器会先发 packDetailsStart，
         再逐类发进度，最后发 packDetailsEnd；旧控制器没有这些帧时按超时/空闲兜底。 -->
    <div v-if="packDetails.visible" class="pack-details-banner"
         :class="{ 'is-warn': packDetails.phase === 'warn', 'is-done': packDetails.phase === 'done' }">
      <span v-if="packDetails.loading" class="pack-details-spinner" aria-hidden="true"></span>
      <span v-else class="pack-details-icon">{{ packDetails.phase === 'warn' ? '⚠️' : '✅' }}</span>
      <span class="pack-details-text">{{ packDetailsText }}</span>
      <button class="pack-details-close" aria-label="close" @click="hidePackDetails">×</button>
    </div>

    <!-- 资产收集插件发来的待导入 URL 提示条（2026-09-26） -->
    <div v-if="pendingAssetUrls.length" class="asset-pending-banner">
      <span class="banner-text">
        {{ $t('NewWebTask.AssetPending', { n: pendingAssetUrls.length }) }}
      </span>
      <button v-if="webTaskConf.TaskIde" class="btn btn-primary btn-sm" style="margin-left:auto;" :disabled="assetImporting" @click="flushPendingAssetUrls">
        {{ $t('NewWebTask.AssetImportNow') }}
      </button>
    </div>

      <!-- 顶部导航标签页 -->
      <nav class="main-navigation">
        <div class="nav-tabs-wrapper">
          <button class="nav-tab" :class="{ active: activeMainTab === 'intercept' }" @click="activeMainTab = 'intercept'">
            <svg class="tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><line x1="9" y1="12" x2="15" y2="12"/></svg>
            {{ cn.NewWebTask_InterceptTab }}
          </button>
          <button class="nav-tab" :class="{ active: activeMainTab === 'task' }" @click="activeMainTab = 'task'">
            <svg class="tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
            {{ cn.NewWebTask_ScanUrl }}
          </button>
          <button class="nav-tab" :class="{ active: activeMainTab === 'settings1' }" @click="activeMainTab = 'settings1'">
            <svg class="tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg>
            {{ cn.NewWebTask_TaskSet1 }}
          </button>
          <button class="nav-tab" :class="{ active: activeMainTab === 'settings2' }" @click="activeMainTab = 'settings2'">
            <svg class="tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg>
            {{ cn.NewWebTask_TaskSet2 }}
          </button>
          <button class="nav-tab" :class="{ active: activeMainTab === 'settings3' }" @click="activeMainTab = 'settings3'">
            <svg class="tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
            {{ cn.NewWebTask_TaskSet3 }}
          </button>
          <button class="nav-tab" :class="{ active: activeMainTab === 'settings4' }" @click="activeMainTab = 'settings4'">
            <svg class="tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="11" width="18" height="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>
            {{ cn.NewWebTask_TaskSet4 }}
          </button>
        </div>
      </nav>

      <!-- 主要内容区域 -->
      <main class="main-content" @contextmenu.prevent="showPluginCtxMenu($event)">

        <!-- ===== 拦截数据包面板（Burp Intercept 同款，2026-09-29）===== -->
        <InterceptTab
            v-show="activeMainTab === 'intercept'"
            ref="interceptTabRef"
            :cn="cn"
            :webTaskConf="webTaskConf"
            :GConfig="GConfig"
            :isListening="isListening"
        />

        <!-- ===== 扫描URL面板（含 HTTP / WS / SSE 子选项卡）===== -->
        <HTTP_WS_SSE_Tab
            v-show="activeMainTab === 'task'"
            ref="scanUrlTabRef"
            :cn="cn"
            :HttpTaskListTableData="HttpTaskListTableData"
            :WebsocketTaskListTableData="WebsocketTaskListTableData"
            :SSETaskListTableData ="SSETaskListTableData"
            :GConfig="GConfig"
            :filterSettings="webTaskConf.FilterSettings"
            :webTaskConf="webTaskConf"
            @openFilter="isFilterVisible = true"
            @sendToReplay="openReplayWithPacket($event)"
            @rowSelected="onRowSelected($event)"
         />

        <!-- ===== 任务设置1面板 ===== -->
        <TaskSettings1Tab
            v-show="activeMainTab === 'settings1'"
            :webTaskConf="webTaskConf"
            :isListening="isListening"
            :listenStatus="listenStatus"
            :listenMsg="listenMsg"
            :installingCert="installingCert"
            :listenBusy="listenBusy"
            @startListening="startListening"
            @installRootCert="installRootCert"
        />

        <!-- ===== 任务设置2面板 ===== -->
        <TaskSettings2Tab
            v-show="activeMainTab === 'settings2'"
            :webTaskConf="webTaskConf"
            @updateVulnSelection="handleUpdateVulnSelection"
            ref="settings2TabRef"
        />

        <!-- ===== 任务设置3面板 ===== -->
        <TaskSettings3Tab
            v-show="activeMainTab === 'settings3'"
            :webTaskConf="webTaskConf"
            :isListening="isListening"
        />

        <!-- ===== 高级设置面板 ===== -->
        <TaskSettings4Tab
            v-show="activeMainTab === 'settings4'"
            :webTaskConf="webTaskConf"
            @SaveTask="SaveTask"
            @saveAndStartScan="saveAndStartScan"
            @SaveScheduledTask="SaveScheduledTask"
            ref="settings4TabRef"
        />
      </main>

      <!-- ===== 过滤器模态框 ===== -->
    <FilterModal
        v-model:visible="isFilterVisible"
        :settings="webTaskConf.FilterSettings"
        @update:settings="Object.assign(webTaskConf.FilterSettings, $event)"
        @apply="onApplyFilter"
    />

    <!-- 插件右键菜单扩展点（taskCreate）：新建任务面板空白处右键可触发插件菜单 -->
    <PluginContextMenu
        :visible="pluginCtx.visible"
        :x="pluginCtx.x"
        :y="pluginCtx.y"
        target="taskCreate"
        :context="{ taskIde: webTaskConf?.TaskIde }"
        @close="pluginCtx.visible = false"
    />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, computed, onMounted, onUnmounted, onBeforeUnmount, watch, toRaw, nextTick } from 'vue'
import type { WebTaskConf,GConfigState,HttpTrafficRow,ScanNode,MatchReplacementRule,DomainItem,ScheduleTask,FilterSettings,WebsocketRow,SSERow,TcpMessage,CollectResult,VulnTemplateCalc,VulnSelectionHistory } from '@/components/type/WebTaskType'
import FingerChainView from '@/components/Fingerprint/FingerChainView.vue'
import { loadTranslations, LanguageDefData } from './js/language'
import { eventBus }  from '@/components/js/utils/eventBus';
import { $alert } from '@/components/js/utils/alert'
import tcpBus from '@/components/js/utils/tcpBus'
import { guardIncomingAutoCrawlFields, normalizeAutoCrawlDepth } from '@/components/js/utils/webTaskConfGuard'
import { extractHostTargetsFromDomains } from '@/components/js/utils/hostScanTemplate'
import { sendTcpCommand, waitTcpResponse } from '@/services/tcpRequest' // 禁止扫描清单预检（2026-11-09，见 CLAUDE.md 3.1044）
// 自动安装根证书的结果明细：节点只回语言无关短代码，文案按界面语言从这里映射
import { certInstallDetailMark, certInstallDetailText } from '@/components/js/utils/certInstallCode'
import { getEncodingType, Log, safeParseMessage } from '@/components/js/tools'
const { t } = useI18n()


// 子组件
import HTTP_WS_SSE_Tab  from '@/components/subcomponent/NewWebTask/HTTP_WS_SSE_Tab.vue'
import InterceptTab     from '@/components/subcomponent/NewWebTask/InterceptTab.vue'
import TaskSettings1Tab from '@/components/subcomponent/NewWebTask/TaskSettings1Tab.vue'
import TaskSettings2Tab from '@/components/subcomponent/NewWebTask/TaskSettings2Tab.vue'
import TaskSettings3Tab from '@/components/subcomponent/NewWebTask/TaskSettings3Tab.vue'
import TaskSettings4Tab from '@/components/subcomponent/NewWebTask/TaskSettings4Tab.vue'
import ReplayHTTP       from '@/components/subcomponent/Replay/ReplayHTTP.vue'
import FilterModal      from '@/components/subcomponent/NewWebTask/FilterModal.vue'
import PluginContextMenu from '@/plugin/PluginContextMenu.vue'

// 插件右键菜单扩展点（taskCreate）：悬浮菜单状态与打开逻辑
const pluginCtx = reactive({ visible: false, x: 0, y: 0 })
function showPluginCtxMenu(e: MouseEvent): void {
  pluginCtx.visible = true
  pluginCtx.x = e.clientX
  pluginCtx.y = e.clientY
}

// ── 类型定义 ────────────────────────────────────────────────────────────────


// ── 实例变量 ─────────────────────────────────────────────────────────────────

let EditMode = false
// 保存取消订阅函数，组件销毁时调用
let unsubscribeTcp: (() => void) | null = null
const isListening  = ref<boolean>(false) // ---- 监听运行状态（true=正在监听，锁定所有输入） ----

// ---- 子组件引用 ----
const scanUrlTabRef   = ref<InstanceType<typeof HTTP_WS_SSE_Tab>  | null>(null)
const interceptTabRef = ref<{ refresh?: () => void } | null>(null)
const settings2TabRef = ref<InstanceType<typeof TaskSettings2Tab> | null>(null)
const settings4TabRef = ref<{ refresh?: () => void; flushPendingAuditUploads?: (taskIde?: string) => void } | null>(null)

// ---- 语言包 ----
const cn = reactive(LanguageDefData) as Record<string, string>
//全局配置
const GConfig = reactive<GConfigState>({
  PageEncoding: 'Auto',
  GuiScanNode:  [],
})

// ---- 添加初始化完成标志位 ----
const isInitialized = ref<boolean>(false)

// ---- Props & Emits ----
const props = defineProps<{
  editTaskData?: Record<string, unknown> | null
}>()

const emit = defineEmits<{
  (e: 'saveTask',       payload: unknown): void
  (e: 'closeEditTask',  taskIde: string):  void
}>()

// ============================================================
// ===== 统一配置对象（所有输入框 v-model 全部绑定这里）======
// ============================================================
let webTaskConf = reactive<WebTaskConf>({
  // -------- 任务设置1：代理 --------
  TaskIde:  '',
  EditMode: false,
  SpecialFlag: 'check', //特殊标记，check=检查 user=用户标记跳过定时任务检查,这个参数用于本身并没有达到定时任务的执行时间,但是用户直接要求马上发起扫描,此时不对定时任务时间进行检查
  CaptureDownProxyAddress:   '',
  SecTestProxyAddress:       '',
  ScanNodeMitmProxyPort:     '8890',
  ControllerProxyListenPort: '8899',
  TaskType:   'normal', //普通扫描任务
  ProxyMode:  'auto',
  MitmProxyAuthUser: '',
  MitmProxyAuthPass: '',
  SelectedEngine: '',
  ScanNodeArr:    [],
  AllowSourceIPs: [],
  DefMatchReplacementRules: [
    {
      Selected: false,
      MatchRulesIde: '',
      Type: 0,
      MatchRules: '.*\\.example\\.com',
      ReplaceContent: 'test.local',
      MatchRulesStatus: true,
      IsRegex: true,
      SpecifyUrl: ''
    }
  ],
  DefDomainListBlackWhite: [
    { Selected: false, BlackWhiteDomain: 'example.com', get BlackWhiteRemarks() { return t('NewWebTask.TestDomain') }, isBlacklist: true, isEnabled: true, BlackWhiteIde: '1' }
  ],

  // -------- 任务设置3 --------
  HostsContent:     '127.0.0.1 localhost\n192.168.1.1 example.com\n10.0.0.1 test.local',
  SkipScanDomainIP: 'example.com\n192.168.1.1\n*.google.com',
  ScanningRange:    '*.test.com',

  // -------- 高级设置 --------
  GlobalCookies:               '',
  DefaultCustomProtocolHeader: '',
  ScanPriority:                'medium',
  ScanConcurrency:             10,
  SmartThreadAdjust:           true,  //2026-10-21 智能调节线程（默认开启）：目标变慢/不可用时自动降并发，恢复后逐步回升；关闭则始终使用固定并发
  RetryCount:                  3,
  Timeout:                     30,
  PageEncoding:                'auto',
  RefreshCookie:               false,
  EnableAutoCrawl:             false, //2026-09-20 启用自动化爬虫（默认关闭）：任务首次下发时由扫描节点按勾选的URL爬一轮同域链接
  HostPortCrawl:               false, //2026-10-29 主机发现端口启用爬虫（默认关闭）：主机扫描发现的 HTTP 端口作为爬虫额外起点并自动加入扫描目标
  AutoCrawlDepth:              3,     //2026-09-20 爬虫深度（默认3层，范围1-10）
  AutoCrawlVisited:            0,     //2026-10-23 爬虫结果统计（控制器随爬虫结果落库回写，编辑任务时回填展示）
  AutoCrawlAccepted:           0,     //2026-10-23 爬虫结果加入扫描目标的条数
  AutoCrawlFailed:             false, //2026-10-23 上次爬取是否整体失败
  AutoCrawlReason:             '',    //2026-10-23 上次爬取失败原因
  AutoCrawlAt:                 '',    //2026-10-23 上次爬取结果落库时间
  FingerprintFilterMode:       'on',  //2026-10-24 默认开启指纹预识别（新建任务自动快速识别并跳过不适用 POC）；off/dry-run/on
  FingerprintActiveProbe:      true,  //2026-10-22 主动指纹探测（默认开启，任务级可关）
  EnableCveLibMatch:           true,  //2026-11-22 版本匹配（默认开启，任务级可关）：站点画像组件版本号按本地 CVE 漏洞库受影响区间自动匹配，命中生成「版本匹配」标签漏洞
  SiteLang:                    '',    //2026-10-24 网站语言：''=自动识别（默认）；unknown/php/java/jsp/aspx/asp/dotnet/go/python 用户指定
  ISMultiNodeScan:             false, //不启用多节点扫描
  IsIncrementalScan:             false, //不启用增量扫描
  RandomAssignScanNode:        true,  //2026-09-10 随机分配扫描节点（默认选中）：选中后保存任务无需选择扫描引擎，扫描时由任意可用节点拉取
  EnablePocScan:               true,  //2026-09-10 启用POC扫描（默认选中）：关闭后任务不下发扫描节点，仅执行AI分析（AI代码审计/AI渗透）
  RealtimeSensitiveMatch:      false, //2026-10-09 实时匹配敏感信息（**默认关闭**）：开启后扫描节点对被动流量（HTTP/WebSocket/SSE 响应内容）按 vuln-000007 规则实时匹配，命中写入「系统总览>扫描结果」
  VulnTemplateCalc: {
    TemplateIde: '',
    CalcVulnResult: [],
    SelectionHistory:[{
      SelectAll:true,
      AddVulnArr:[],
      SubVulnArr:[],
      SearchKey:'',
      IsGlobalAdjustment:false,
      IsScopeTemplateOnly:true
    }],
    SearchKey:'',
  },
  // -------- 任务基本信息 --------
  TaskName:   '',
  TaskRemark: '',
  ScheduleTask: { //定时任务
    Type:      'daily',
    StartDate: '',       // 开始日期
    EndDate:   '',       // 结束日期
    StartTime: '00:00',  // 开始执行时间
    EndTime:   '23:59',  // 结束执行时间
    Weekdays:  [],       // 周选择 [1,2,3...]
    MonthDays: [],       // 月日期选择 [1,5,10,31...]
  },

  // -------- 过滤器设置 --------
  FilterSettings: {
    NotDisplayedFailedAccess: true,
    binary:                   true,
    blacklistedDomains:       true,
    caseSensitive:            false,
    clientError:              true,
    css:                      true,
    extensionHide:            'js,gif,jpg,png,css,bpm,jpeg',
    extensionHideEnabled:     false,
    extensionShow:            'aspx,jsp,php,txt,html,zip,rar',
    extensionShowEnabled:     false,
    html:                     true,
    images:                   true,
    js:                       true,
    json:                     true,
    notIncludedInSearch:      false,
    redirect:                 true,
    regular:                  false,
    searchText:               '',
    serverError:              true,
    success:                  true,
    text:                     true,
    whitelistedDomains:       '',
    xml:                      true,
  },
})

//把这个新建任务定时任务对象复制一份,记录定时任务用户设置的时间,方便添加完任务之后继承用户选择的定时任务时间
let scheduleTaskCache: ScheduleTask = structuredClone(toRaw(webTaskConf.ScheduleTask))

// ---- 表格数据（HTTP流量，共享给 ScanUrlTab > ScanUrlHttpTab）----
const HttpTaskListTableData        = ref<HttpTrafficRow[]>([])

// ── 编辑任务：此前识别的站点指纹画像（2026-10-24） ──
const editProfiles          = ref<any[]>([])
const editProfilesTruncated = ref(false)
const editProfilesLoading = ref(false)
let   editProfilesTimer: ReturnType<typeof setTimeout> | null = null

/** 从扫描URL表格提取去重域名 → 查控制器缓存画像（编辑模式专用）。 */
function loadEditTaskProfiles(): void {
  if (!props.editTaskData || !webTaskConf.TaskIde) return
  const domains: string[] = []
  const seen = new Set<string>()
  for (const row of HttpTaskListTableData.value) {
    const d = String(row.Domain || '').trim()
    if (!d || seen.has(d)) continue
    seen.add(d)
    domains.push(d)
    if (domains.length >= 50) break
  }
  editProfilesTruncated.value = seen.size > 50
  if (domains.length === 0) return
  editProfilesLoading.value = true
  window.api?.TcpSend('MainGui', 'FingerProfileLookup', '', '', JSON.stringify({
    CommandA: 'FingerProfileLookup',
    Data: { TaskIde: webTaskConf.TaskIde, Domains: domains },
  }))
  // 回包超时兜底：不阻塞界面
  if (editProfilesTimer) clearTimeout(editProfilesTimer)
  editProfilesTimer = setTimeout(() => { editProfilesLoading.value = false }, 5000)
}

// 2026-11-22：编辑弹窗打开后主动查画像（此前只依赖 packDetailsEnd——包加载慢或旧控制器
// 不发该帧时画像卡一直不出现）；URL 行就绪（0→N）后再补查一次，保证域名列表已取到。
watch(() => props.editTaskData, (v) => {
  if (v && webTaskConf.TaskIde) setTimeout(loadEditTaskProfiles, 300)
}, { immediate: true })
watch(() => HttpTaskListTableData.value.length, (n, o) => {
  if (props.editTaskData && n > 0 && !o) loadEditTaskProfiles()
})
const WebsocketTaskListTableData   = ref<WebsocketRow[]>([])
const SSETaskListTableData         = ref<SSERow[]>([])
// ---- 监听状态 ----
const listenStatus      = ref<boolean | null>(null)
let   listenMsg         = ref<string | null>(null)
let   listenStatusTimer: ReturnType<typeof setTimeout> | null = null

// ---- 自动安装根证书（2026-09-23）----
// 安装要广播给所有在线扫描节点并等回执（最长达数十秒），因此需要"进行中"态避免重复点击，
// 并设一个兜底定时器：节点全部离线/回执丢失时不能让按钮永久卡死。
const installingCert = ref<boolean>(false)
let   installingCertTimer: ReturnType<typeof setTimeout> | null = null

// ---- 监听指令进行中（2026-10-19）----
// 用户报障：「新建Web任务 > 任务设置 > 被动流量端口监听设置」的启动按钮**点太快会启动失败**。
// 根因：按钮"点击即发指令、期间不禁用"——连点两下会发出两条 newWebTaskStartListen（第二下若赶在
// 回包之前，isListening 仍是 false，不会走成"停止"），控制器/扫描节点的 MITMStart 被后一条打断，
// 最终端口没起来。
// 约定：指令发出 → 立刻置 listenBusy（按钮禁用 + 卡片输入框锁定）→ 收到控制器/扫描节点回包
// （成功/失败/节点掉线）才恢复；并设兜底定时器，避免回执丢失时按钮永久禁用。
const listenBusy = ref<boolean>(false)
let   listenBusyTimer: ReturnType<typeof setTimeout> | null = null
// 兜底上限：控制器侧是 1s 轮询等扫描节点结果（见 dispatch/NewWebTask.go 的 waitForControllerResult），
// 首次启动 MITM 还要在本机生成证书，都给足余量；60s 内无回包即判定"回执丢失"并恢复按钮。
const LISTEN_BUSY_TIMEOUT_MS = 60000

// 指令发出后立即进入"进行中"：禁用按钮、启动兜底定时器
function beginListenBusy(): void {
  listenBusy.value = true
  if (listenBusyTimer) clearTimeout(listenBusyTimer)
  listenBusyTimer = setTimeout(() => {
    listenBusyTimer = null
    if (!listenBusy.value) return
    listenBusy.value = false
    $alert.warning(t('common.passiveListenLabel'), t('NewWebTask.ListenBusyTimeout', { sec: LISTEN_BUSY_TIMEOUT_MS / 1000 }), 10000)
  }, LISTEN_BUSY_TIMEOUT_MS)
}

// 收到回包（或连接断开/本地已判定状态）后退出"进行中"
function endListenBusy(): void {
  listenBusy.value = false
  if (listenBusyTimer) {
    clearTimeout(listenBusyTimer)
    listenBusyTimer = null
  }
}

// ---- 主 Tab ----
const activeMainTab = ref<string>('task')

// ---- 过滤器模态框 ----
const isFilterVisible = ref<boolean>(false)
const toggleModal = (): void => { isFilterVisible.value = !isFilterVisible.value }

const showAll = (): void => {
  Object.keys(webTaskConf.FilterSettings).forEach((key) => {
    if (typeof webTaskConf.FilterSettings[key] === 'boolean') {
      webTaskConf.FilterSettings[key as keyof FilterSettings] = true as never
    }
  })
}

const hideAll = (): void => {
  Object.keys(webTaskConf.FilterSettings).forEach((key) => {
    if (typeof webTaskConf.FilterSettings[key] === 'boolean') {
      webTaskConf.FilterSettings[key as keyof FilterSettings] = false as never
    }
  })
}

const applyFilter = (): void => {
  console.log('应用过滤器:', JSON.parse(JSON.stringify(webTaskConf.FilterSettings)))
  $alert.success(t('common.tip'), t('NewWebTask.FilterApplied'))
  toggleModal()
}

// ---- 过滤器模态框拖动 ----
const modalDragging = ref<boolean>(false)
const modalStartX   = ref<number>(0)
const modalStartY   = ref<number>(0)
const modalOffsetX  = ref<number>(0)
const modalOffsetY  = ref<number>(0)

const startModalDrag = (event: MouseEvent): void => {
  modalDragging.value = true
  modalStartX.value   = event.clientX - modalOffsetX.value
  modalStartY.value   = event.clientY - modalOffsetY.value
  document.addEventListener('mousemove', onModalDrag)
  document.addEventListener('mouseup',   stopModalDrag)
  document.body.style.userSelect = 'none'
  event.preventDefault()
}

const onModalDrag = (event: MouseEvent): void => {
  if (!modalDragging.value) return
  modalOffsetX.value = event.clientX - modalStartX.value
  modalOffsetY.value = event.clientY - modalStartY.value
}

const stopModalDrag = (): void => {
  modalDragging.value = false
  document.removeEventListener('mousemove', onModalDrag)
  document.removeEventListener('mouseup',   stopModalDrag)
  document.body.style.userSelect = ''
}

//应用过滤器
function onApplyFilter(newSettings: Partial<FilterSettings>): void {
  console.log('过滤器参数:', newSettings)
  Object.assign(webTaskConf.FilterSettings, newSettings)
  console.log('[过滤器] 已应用:', JSON.parse(JSON.stringify(webTaskConf.FilterSettings)))
}

// ============================================================
// ===== 收集整个页面所有配置为完整 JSON 对象 =================
// ============================================================
function collectAllPageData(actionType: string = 'unknown', CommandA: string = ''): string {
  const HttpSelectedScanUrlRowIde = HttpTaskListTableData.value
      .filter((item) => item.Selected)
      .map((item) => item.IdeTraffic)
  // 2026-10-15：权限标记（扫描URL 表格右键「标记」）——只收**已标记**的行，键=数据包标识，
  // 值='high'（高权限账号）/ 'low'（低权限账号），供后续自动越权测试（高低权限会话对比）。
  // 与 HttpSelectedScanUrlRowIde **正交**：勾选决定扫哪些包，标记只描述"这条包是谁的会话"。
  const HttpAuthzMarks: Record<string, string> = {}
  // 2026-10-21：根域名标记（扫描URL 表格右键「标记为根域名」）——只收已标记的行，
  // 键=数据包标识，值=该行的站点根路径（如 "/pass/"）。扫描节点只对 single-domain POC 使用它；
  // 未标记的行不入表，节点仍按主机根拼接（同一任务可混合两种口径）。
  const HttpRootDomainMarks: Record<string, string> = {}
  HttpTaskListTableData.value.forEach((item) => {
    const role = String(item.AuthzMark || '')
    if (role === 'high' || role === 'low') HttpAuthzMarks[item.IdeTraffic] = role
    if (item.RootDomainMark) HttpRootDomainMarks[item.IdeTraffic] = String(item.RootPath || '/')
  })
  const WsSelectedScanUrlRowIde = WebsocketTaskListTableData.value
      .filter((item) => (item as Record<string, unknown>).Selected)
      .map((item) => item.IdeTraffic)
  const SSESelectedScanUrlRowIde = SSETaskListTableData.value
      .filter((item) => (item as Record<string, unknown>).Selected)
      .map((item) => item.IdeTraffic)
  const SelectedVulnIds = settings2TabRef.value?.vulnTemplates

  const vulnFiltered =
      SelectedVulnIds
          ?.filter(v => v.selected)
          .map(v => String(v.id)) ?? []


  const SelectedVulnIdsAdd: string[] = [] //在漏洞模版外添加额外的漏洞
  const SelectedVulnIdsSub: string[] = [] //在漏洞模版外减少某些漏洞

  const result: CollectResult = {
    CommandA,
    Data: {
      ...JSON.parse(JSON.stringify(webTaskConf)), //深拷贝 webTaskConf，然后把它的所有字段t('NewWebTask.Flatten')到当前对象里
      _action:                   actionType,
      CreateTime:                new Date().toISOString(), // utc时间
      HttpSelectedScanUrlRowIde,
      HttpAuthzMarks,
      HttpRootDomainMarks,
      WsSelectedScanUrlRowIde,
      SSESelectedScanUrlRowIde,
      SelectedVulnIds:    vulnFiltered,
      SelectedVulnIdsAdd,
      SelectedVulnIdsSub,
      // 2026-09-09 入库瘦身 / 2026-09-10 FilterSettings 彻底出库：以下字段为 GUI 显示数据，
      // 与扫描任务无关——不入任务配置（FilterSettings 默认值收归 GUI 本地，控制器不再存/发；
      //   节点列表由 GetSetConfig 独立推送、编码组由 GUI getEncodingType 独立拉取）
      FilterSettings: undefined,
      ScanNodeArr: [],
      EncodingGroups: [],
      // 仅用于"新建草稿响应"的瞬时标记，绝不随保存提交（控制器侧也会再清一次）。
      IsNewDraft: false,
    },
  }

  return toSafeJson(result)
}

function toSafeJson(obj: unknown): string {
  try   { return JSON.stringify(obj) }
  catch { return '{}' }
}

// ---- 打印操作结果 ----
function printActionResult(success: boolean, actionLabel: string): void {
  const icon   = success ? '✅' : '❌'
  const status = success ? t('common.success') : t('common.failed')
  console.log(
      `%c${icon} [${actionLabel}] 操作${status}`,
      success ? 'color:#28a745;font-weight:bold;' : 'color:#dc3545;font-weight:bold;'
  )
}

// ============================================================
// ===== 行被选中（子组件回调）===============================
// ============================================================
function onRowSelected(row: HttpTrafficRow): void {
  // 父组件可在此做全局处理（如记录当前选中行）
  console.log('[NewWebTask] 选中行:', row.IdeTraffic)
}

// ============================================================
// ===== 发送到重放模块 =======================================
// ============================================================
function openReplayWithPacket(row: HttpTrafficRow): void {
  const packetData = {
    name:                `${row.Method || 'GET'} ${row.Title || ''} ${row.Domain || ''}${row.Url || row.URL || ''}`,
    Title:               row.Title,
    IdeTraffic:          row.IdeTraffic,
    requestText:         row.RawRequestOriginal  || row.RawRequestModified  || '',
    responseText:        row.RawResponseOriginal || row.RawResponseModified || '',
    targetHost:          row.Domain || row.RemoteIp || '',
    isHttps:             ((row.Proto as string) || '').toLowerCase() === 'https',
    method:              row.Method || 'GET',
    Domain:              row.Domain,
    Url:                 row.Url || row.URL,
    Method:              row.Method,
    Proto:               row.Proto,
    RawRequestOriginal:  row.RawRequestOriginal  || '',
    RawResponseOriginal: row.RawResponseOriginal || '',
    wsFlag:              row.wsFlag    || 0,
    packetType:          row.packetType || 'http',
    wsUrl:               row.wsUrl     || '',
    wsHandshakeHeader:   row.RawRequestOriginal || '',
    WebSocketSendMessage:     row.WebSocketSendMessage     || '',
    WebSocketResponseMessage: row.WebSocketResponseMessage || '',
    SSEUrl:          row.SSEUrl          || '',
    SSEHeader:       row.SSEHeader       || '',
    SSESendText:     row.SSESendText     || '',
    SSEResponseMessage: row.SSEResponseMessage || '',
    SSEEventType:    row.SSEEventType    || '',
  }
  nextTick(() => {
    eventBus.emit('sendToReplay', JSON.parse(JSON.stringify(packetData)))
  })
}

//更新用户设置的扫描模板规则
// 父组件中的处理函数示例
function handleUpdateVulnSelection(calcObj: any) {
  webTaskConf.VulnTemplateCalc = calcObj
  // 如果后端外层还需要平铺的 TemplateIde，也可以顺便赋值：
  //webTaskConf.TemplateIde = calcObj.TemplateIde
}

/*const onUpdateVulnSelection = (data:any) => {

  webTaskConf.SelectionHistory = data.SelectionHistory
  webTaskConf.TemplateIde = data.TemplateIde
}*/

// ============================================================
// ===== 开始/停止监听 ========================================
// ============================================================
async function startListening(): Promise<void> {
  // 2026-10-19 防连点：指令在途时一律忽略后续点击（比"按钮禁用"更硬的一道闸——
  // 禁用生效前的极短窗口、键盘回车/自动化触发都在此被拦下）。否则两条启动指令会互相打断，
  // 表现为"点了启动但监听没起来"。
  if (listenBusy.value) return

  listenMsg.value = null
  const selectedEngineUUID = webTaskConf.SelectedEngine
  if (!selectedEngineUUID) {
    $alert.warning(t('NewWebTask.SelectEngineFirst'), t('NewWebTask.SelectNodeFirst'))
    return
  }

  // 本次是"停止"还是"启动"必须与按钮当时显示的一致——所以先定格再发指令
  const stopping = isListening.value
  try {
    if (stopping) {
      const jsonData = collectAllPageData(t('NewWebTask.StopListen'), 'newWebTaskStopListen')
      beginListenBusy()
      await window.api?.TcpSend('MainGui', 'newWebTaskStopListen', selectedEngineUUID, '', toRaw(jsonData))
      tcpBus.emitMsgTips('', '已发送停止指令,请等待是否停止成功', 1)
      return
    }

    const jsonData = collectAllPageData(t('NewWebTask.StartListen'), 'newWebTaskStartListen')
    beginListenBusy()
    await window.api?.TcpSend('MainGui', 'newWebTaskStartListen', selectedEngineUUID, '', toRaw(jsonData))
    tcpBus.emitMsgTips('', '已发送启动指令,请等待是否启动成功', 1)
    if (webTaskConf.MitmProxyAuthUser !== '' || webTaskConf.MitmProxyAuthPass !== '') {
      $alert.info(t('NewWebTask.PassiveProxyTipTitle'), t('NewWebTask.ProxyAuthHint'), 6000)
    }
  } catch (e) {
    // 指令根本没发出去：立刻恢复按钮，别让用户干等超时
    endListenBusy()
    console.error('[新建web任务] 发送监听指令失败:', e)
    $alert.error(t('common.error'), t('NewWebTask.ListenCmdSendFail'), 10000)
  }
}

// ============================================================
// ===== 自动安装根证书（2026-09-23）==========================
// ============================================================
// 为什么装到扫描节点而不是本机：用户浏览器可能被调度到任意一台在线扫描节点
// （direct/local 模式浏览器直连节点端口；shared 模式虽经控制器中转，但 TLS 解密仍由
// 节点的 MITM 实例完成）。只装一台就会出现"有时候能抓包、有时候不能"。
//
// 控制器侧会广播给**所有在线扫描节点**并聚合回执，结果通过
// `installMitmRootCertResult` 回传（见 NewWebTask 的 TCP 订阅分支）。
async function installRootCert(): Promise<void> {
  if (installingCert.value) return

  installingCert.value = true
  tcpBus.emitMsgTips('', t('TaskSettings1Tab.InstallingRootCert'), 1)

  try {
    // 目标 UUID 留空：装到哪台由控制器决定（所有在线节点）。Command2 是安装指令名。
    await window.api?.TcpSend('MainGui', 'installMitmRootCert', '', '', {})

    // 兜底超时：控制器侧最长等 30s（见 MitmRootCert.go 的 mitmCertWaitTimeout），
    // 这里多给 10s 余量。若回执丢失，至少让按钮恢复可用而不是永久转圈。
    if (installingCertTimer) clearTimeout(installingCertTimer)
    installingCertTimer = setTimeout(() => {
      if (installingCert.value) {
        installingCert.value = false
        $alert.warning(t('TaskSettings1Tab.InstallRootCertBtn'), t('TaskSettings1Tab.InstallRootCertTimeout'), 10000)
      }
    }, 40000)
  } catch (e) {
    installingCert.value = false
    console.error('[自动安装根证书] 发送指令失败:', e)
    $alert.error(t('common.error'), t('TaskSettings1Tab.InstallRootCertSendFail'), 10000)
  }
}

// 处理控制器回传的安装聚合结果（无论成败都提示用户——用户明确要求）
function handleInstallRootCertResult(jsonData: unknown): void {
  installingCert.value = false
  if (installingCertTimer) {
    clearTimeout(installingCertTimer)
    installingCertTimer = null
  }

  let res: Record<string, unknown>
  try {
    res = typeof jsonData === 'string'
        ? (JSON.parse(jsonData) as Record<string, unknown>)
        : (jsonData as Record<string, unknown>)
  } catch (e) {
    console.error('[自动安装根证书] 解析结果失败:', e, jsonData)
    $alert.error(t('common.error'), t('TaskSettings1Tab.InstallRootCertBadResult'), 10000)
    return
  }

  const total   = Number(res.Total ?? 0)
  const ok      = Number(res.OK ?? 0)
  const failed  = Number(res.Failed ?? 0)
  const pending = Number(res.Pending ?? 0)
  const details = Array.isArray(res.Details) ? (res.Details as Array<Record<string, unknown>>) : []

  // 逐节点明细：多节点部署时用户需要知道"哪台成功、哪台需要提权"
  //
  // 文案按**短代码**取语言包（2026-10-16）：节点只回 Code（语言无关），
  // 中文/英文各按界面语言渲染；认不出代码时（旧节点）回退节点原文。
  // 结构：{ok, ok-partial, ok-user, need-root, failed, no-cert} → 见 js/utils/certInstallCode.ts
  const lines: string[] = []
  for (const d of details) {
    const name = String(d.NodeName || d.NodeUUID || '?')
    const msg  = certInstallDetailText(d, (k) => t(k))
    lines.push(`${certInstallDetailMark(d)} ${name}: ${msg}`)
  }

  const summary = t('TaskSettings1Tab.InstallRootCertSummary', { total, ok, failed, pending })
  // 控制器兜底说明（"尚未生成根证书"/"没有在线节点"只在 res.Message 里，明细为空时必须显示，
  // 否则用户只看到"共 0 个扫描节点：成功 0…"这种没有信息量的汇总）
  const ctlMsg = String(res.Message || '').trim()
  const parts  = [summary]
  if (ctlMsg) parts.push(ctlMsg)
  if (lines.length) parts.push(lines.join('\n'))
  const body = parts.join('\n\n')

  if (res.Success === true) {
    printActionResult(true, t('TaskSettings1Tab.InstallRootCertBtn'))
    $alert.success(t('TaskSettings1Tab.InstallRootCertBtn'), body, 15000)
  } else {
    printActionResult(false, t('TaskSettings1Tab.InstallRootCertBtn'))
    $alert.error(t('TaskSettings1Tab.InstallRootCertBtn'), body, 20000)
  }
}

// 2026-09-12：保存/保存并开始/添加定时任务前，若被动代理（MITM）仍在监听则先关闭。
// 用户常忘记点「停止监听」，导致任务已添加但控制器与扫描节点两侧的 MITM 端口一直占用。
// 复用停止按钮同款指令 newWebTaskStopListen：控制器停自己的监听器（StopProxyListener）
// 并把指令转发给扫描节点，控制器与本节点两侧端口一并关闭。
// 返回是否发送了停止指令。
async function stopPassiveListenBeforeSave(): Promise<boolean> {
  if (!isListening.value) return false
  const selectedEngineUUID = webTaskConf.SelectedEngine
  const stopData = collectAllPageData(t('NewWebTask.StopListen'), 'newWebTaskStopListen')
  // 先置本地状态：保存成功后 webTaskConf.TaskIde 会被清空，停止回包会因 TaskIde 不匹配
  // 被过滤，若不先置位界面会残留「监听中」状态
  isListening.value  = false
  listenStatus.value = null
  listenMsg.value    = '已自动停止被动代理监听'
  endListenBusy() // 保存前主动停止：启动/停止指令的等待就此作废，别把按钮留在禁用态
  await window.api?.TcpSend('MainGui', 'newWebTaskStopListen', selectedEngineUUID, '', toRaw(stopData))
  tcpBus.emitMsgTips('', '检测到被动代理仍在监听，已在保存任务前发送停止指令', 1)
  return true
}

//checkPackSelected 检查是否存在选中的数据包,如果未选中任何数据包扫描其实没有任何意义
function checkPackSelected(): boolean {
  const http = HttpTaskListTableData.value
  for (let i = 0; i < http.length; i++) {
    if (http[i].Selected) return true
  }

  const ws = WebsocketTaskListTableData.value
  for (let i = 0; i < ws.length; i++) {
    if ((ws[i] as Record<string, unknown>).Selected) return true
  }

  const sse = SSETaskListTableData.value
  for (let i = 0; i < sse.length; i++) {
    if ((sse[i] as Record<string, unknown>).Selected) return true
  }

  return false
}

// ============================================================
// ===== 禁止扫描清单预检（2026-11-09，见 CLAUDE.md 3.1044）====
// ============================================================
// 收集本次将参与扫描的目标（勾选行域名 + 主机扫描目标），供控制器做禁止扫描匹配。
// 只收 host 口径即可：控制器 MatchTarget 会自行从 URL/host:port 提取主机部分。
function collectScanTargetsForDenyCheck(): string[] {
  const set = new Set<string>()
  const add = (v: unknown) => {
    const s = String(v ?? '').trim()
    if (s) set.add(s)
  }
  HttpTaskListTableData.value.filter(i => i.Selected).forEach(i => {
    add(i.Domain)
    add(i.URL)
  })
  WebsocketTaskListTableData.value.filter(i => (i as Record<string, unknown>).Selected).forEach(i => {
    add((i as Record<string, unknown>).Domain)
  })
  SSETaskListTableData.value.filter(i => (i as Record<string, unknown>).Selected).forEach(i => {
    add((i as Record<string, unknown>).Domain)
  })
  if (webTaskConf.HostScanConf) {
    (webTaskConf.HostScanConf.Targets || []).forEach(add)
  }
  return [...set]
}

// 调控制器 DenyScanCheck 匹配（内含"保存任务时自动获取一次清单"），命中则弹窗阻断。
// 弹窗文案：命中明细 + 引导语（需要官网申请解禁；未登录/未激活时先提示登录）。
// 2026-11-15 修复（见 CLAUDE.md 3.1109）：控制器对 DenyScanCheck 的**回包通道是
// DenyScanCheckResult（非同名）**——原 requestTcp('DenyScanCheck') 按请求名订阅永远等
// 不到回包，每次保存都白等满 25s 超时才放行（与 pluginHost 当年 GetTaskList→TaskListData
// 同款坑）。改按回包通道等待；并把 {CommandA,Data} 外壳解包出业务字段（与 aiRequest 同口径）。
async function checkDenyScanBeforeSave(targets: string[]): Promise<boolean> {
  let res: any = null
  try {
    await sendTcpCommand('DenyScanCheck', { targets })
    const reply = await waitTcpResponse('DenyScanCheckResult', 25000)
    res = (reply && typeof reply === 'object' && Object.prototype.hasOwnProperty.call(reply, 'Data'))
      ? (reply as any).Data
      : reply
  } catch {
    return true // 预检通道异常（超时/断连）不阻塞：控制器落库前硬校验兜底
  }
  if (!res || res.success === false || res.blocked !== true) return true
  const hits = Array.isArray(res.hits) ? res.hits.join('、') : ''
  if (res.needLogin) {
    $alert.error(t('NewWebTask.DenyScan.Title'), t('NewWebTask.DenyScan.NeedLogin', { hits }), 0)
  } else {
    $alert.error(t('NewWebTask.DenyScan.Title'), t('NewWebTask.DenyScan.Blocked', { hits }), 0)
  }
  return false
}

//添加扫描任务
//任务状态 0=已停止 1=等待调度 2=正在扫描 3=暂停扫描 4=扫描完成  5 = 正在排队  6 = 扫描异常 7 = 已取消 8 = 已挂起
async function AddSaveTask(TaskStatus: number, actionType: string): Promise<void> {
  const selectedEngineUUID = webTaskConf.SelectedEngine
  //检查是否勾选扫描的URL地址
  if (!checkPackSelected()) {
    $alert.error(t('common.error'), t('NewWebTask.NoUrlSelected'), 5000)
    return
  }

  // 获取子组件实际选中的模板 ID
  const actualTemplateId = settings2TabRef.value?.selectedTemplateId ?? ''

  if (!actualTemplateId) {
    $alert.error(t('common.error'), t('NewWebTask.SelectTemplateFirst'))
    return
  }

  // 同时保证父组件的 VulnTemplateCalc 也同步为最新（避免后续其他逻辑误读）
  if (webTaskConf.VulnTemplateCalc.TemplateIde !== actualTemplateId) {
    webTaskConf.VulnTemplateCalc.TemplateIde = actualTemplateId
  }

  const success = !!(webTaskConf.TaskName && webTaskConf.TaskName.trim() !== '')
  if (!success) {
    $alert.error(t('common.error'), t('NewWebTask.TaskNameRequired'))
    return
  }

  // 2026-09-10 随机分配扫描节点：选中后无需在扫描引擎中选择节点即可保存任务，
  // 扫描时由任意可用节点拉取执行（控制器拉模式本就按"哪个节点请求就分给谁"分配）
  if (webTaskConf.ISMultiNodeScan === false && webTaskConf.RandomAssignScanNode !== true) {
    if (!selectedEngineUUID) {
      $alert.warning(t('NewWebTask.SelectEngineFirst'), t('NewWebTask.SelectNodeFirst'))
      return
    }
  }

  // 2026-09-10 「保存并开始 / 添加定时任务」时校验：启用POC扫描、启用本任务 AI 渗透分析、
  // 启用代码审计粗筛、启用 SCA 组件漏洞扫描（2026-10-25 加第四项）至少开启一项，
  // 否则任务既不扫描也不做任何 AI 分析，执行没有意义。
  // 判断口径与 AI 渗透分析卡的开关默认值一致（缺省/undefined 视为选中，与 UI 显示一致）；
  // 普通「保存」（TaskStatus=0 已停止）不拦截——用户可以之后再开启。
  if (TaskStatus !== 0) {
    const pocOn = webTaskConf.EnablePocScan !== false
    const aiOn = webTaskConf.AiSettings?.Enabled !== false
    const auditOn = webTaskConf.AiSettings?.AuditSettings?.Enabled !== false
    const scaOn = webTaskConf.AiSettings?.ScaEnabled === true
    if (!pocOn && !aiOn && !auditOn && !scaOn) {
      $alert.warning(
        t('NewWebTask.NothingToRun'),
        t('NewWebTask.AllDisabledWarning')
      )
      return
    }
  }

  // 2026-10-25 主机扫描（混合任务）：勾选后从勾选扫描的 URL 行提取主机/域名（去重）作为
  // 主机扫描目标；没有任何可提取目标时三种保存动作统一阻断（主机扫描无从谈起）。
  if (webTaskConf.HostScanConf) {
    const hostTargets = extractHostTargetsFromDomains(
      HttpTaskListTableData.value
        .filter(item => item.Selected)
        .map(item => String((item as Record<string, unknown>).Domain || '')))
    if (!hostTargets.length) {
      $alert.warning(t('common.hostScanAttach'), t('NewWebTask.HostScanTargetsRequired'))
      return
    }
    webTaskConf.HostScanConf.Targets = hostTargets
  }

  // ── 禁止扫描清单预检（2026-11-09，见 CLAUDE.md 3.1044）──
  // 三个保存动作统一拦截：目标命中"禁止扫描 IP/域名清单"且未被用户解封 → 弹窗阻断。
  // 匹配在控制器侧做（GUI 不持有清单明文）；预检通道异常时不阻塞——控制器
  // SaveWebTask 落库前还有硬校验兜底。附带目标明文进 ScanTargetList 供硬校验。
  const denyScanTargets = collectScanTargetsForDenyCheck()
  webTaskConf.ScanTargetList = denyScanTargets
  if (denyScanTargets.length && !(await checkDenyScanBeforeSave(denyScanTargets))) {
    return
  }

  webTaskConf.EditMode  = EditMode
  webTaskConf.TaskType  = 'normal' //普通扫描任务=normal 定时任务=scheduled

  if (actionType === 'SaveScheduledTask') { //定时任务
    webTaskConf.TaskType = 'scheduled' //普通扫描任务=normal 定时任务=scheduled
  }

  webTaskConf.TaskStatus = TaskStatus //任务状态 0=已停止 1=等待调度 2=正在扫描 3=暂停扫描 4=扫描完成  5 = 正在排队  6 = 扫描异常 7 = 已取消 8 = 已挂起

  // 2026-09-12：保存前先关闭仍在运行的被动代理监听（三个保存入口共用本函数）——
  // 必须在 SaveTask 之前发送：保存成功后控制器会派发新的 TaskIde，旧任务的监听器
  // 就再也无法按 TaskIde 关闭了（会一直占用控制器与扫描节点两侧端口）。
  await stopPassiveListenBeforeSave()

  const jsonData = collectAllPageData(actionType, 'SaveTask')
  await window.api?.TcpSend('MainGui', 'SaveTask', selectedEngineUUID, '', toRaw(jsonData))
  printActionResult(success, actionType)
}

// ===== 保存任务 =============================================
//保存任务
async function SaveTask(): Promise<void> {
  const confirmed = await $alert.confirm('Save Task', '保存任务并不会立即扫描,仅将任务保存到任务列表,需要手动从任务列表点击立即扫描才会正常发起扫描!', {
    type:        'warning',
    confirmText: t('common.ok'),
  })

  if (confirmed) {
    await AddSaveTask(0, 'SaveTask') //TaskStatus =0 已停止
  }
}

//保存并开始扫描
async function saveAndStartScan(): Promise<void> {
  const confirmed = await $alert.confirm('Save Task', t('common.writeRiskWarning'), {
    type:        'error',
    confirmText: t('common.ok'),
  })

  if (confirmed) {
    await AddSaveTask(5, 'SaveAndStartScan') //TaskStatus =5 正在排队
  }
}

//保存定时任务
async function SaveScheduledTask(): Promise<void> {
  console.log('保存定时任务啦')
  await AddSaveTask(1, 'SaveScheduledTask') //TaskStatus=1 等待调度
}

// ============================================================
// ===== TCP 数据业务函数 =====================================
// ============================================================

//新建web扫描任务 默认配置
function webScanTaskDefConf(jsonData: unknown): void {
  try {
    const parsed = typeof jsonData === 'string' ? JSON.parse(jsonData) : jsonData
    // 2026-09-10：FilterSettings 默认值收归 GUI——防御性剔除配置携带的 FilterSettings
    // （旧库任务配置仍存有全 false 值，回灌会覆盖本地默认值导致过滤器隐藏全部数据包）
    if (parsed && typeof parsed === 'object' && 'FilterSettings' in parsed) {
      delete (parsed as Record<string, unknown>).FilterSettings
    }

    // ★★ 端口字段防覆盖（2026-10-15 修复）★★
    // 症状：用户在「被动流量端口监听设置 > 扫描节点端口」已填 8899，点「启动」后被改回 8891。
    // 根因：控制器对这两个端口**没有默认值**，全新 GUI 注册 / 节点上线时 SettingFun 推来的
    //   `NewWebTaskConfig` 里 `ScanNodeMitmProxyPort` 是空串；直接 `Object.assign` 会用空串
    //   **覆盖用户已填的值**，紧随其后的兜底又把空串写成 `8891` —— 用户填的端口就这样"被还原"。
    // 正确语义（与 hosts / DNS "空值不修改" 同源）：**回包为空一律不覆盖本地已有值**；
    //   只有"回包为空 **且** 本地也为空"时才落默认端口。
    const portFields = ['ScanNodeMitmProxyPort', 'ControllerProxyListenPort'] as const
    const portDefaults: Record<(typeof portFields)[number], string> = {
      ScanNodeMitmProxyPort:     '8891',
      ControllerProxyListenPort: '8899',
    }
    const localPorts = portFields.map((f) => ({
      f,
      v: (webTaskConf as unknown as Record<string, unknown>)[f],
    }))
    // 回包为空的端口键：从回包里删掉（Object.assign 无法跳键），让本地值不被覆盖
    for (const { f } of localPorts) {
      const incoming = (parsed as Record<string, unknown> | null | undefined)?.[f]
      if ((typeof incoming !== 'string' || incoming.trim() === '') && parsed && typeof parsed === 'object') {
        delete (parsed as Record<string, unknown>)[f]
      }
    }

    // 2026-10-24 爬虫字段防覆盖（与端口字段同口径）：扫描节点上线/重连时控制器会推送
    // 新建任务默认配置（TaskIde 为空），零值爬虫字段会把用户已勾选的开关抹掉、深度写成 0
    // （用户报障"勾了自动化爬虫但任务从未爬取"，库中任务 AutoCrawlDepth=0 即覆盖痕迹）。
    guardIncomingAutoCrawlFields(parsed)

    Object.assign(webTaskConf, parsed)

    // 2026-10-15：任务配置里的权限标记（HttpAuthzMarks）→ 待应用表 + 立即应用到已到的行。
    // 只收 'high'/'low' 两个合法值（脏数据忽略，不做二次推导）；行后到时由 applyPendingAuthzMarks 补应用。
    const incomingMarks = (parsed as Record<string, unknown> | null | undefined)?.HttpAuthzMarks
    if (incomingMarks && typeof incomingMarks === 'object' && !Array.isArray(incomingMarks)) {
      const clean: Record<string, string> = {}
      Object.entries(incomingMarks as Record<string, unknown>).forEach(([ide, role]) => {
        if (ide && (role === 'high' || role === 'low')) clean[ide] = role
      })
      pendingAuthzMarks = clean
      applyPendingAuthzMarks()
    }

    // 2026-10-21：根域名标记（HttpRootDomainMarks）→ 待应用表 + 立即应用到已到的行。
    // 值必须是**非空路径字符串**；键=数据包标识，行后到时由 applyPendingRootDomainMarks 补应用。
    const incomingRootMarks = (parsed as Record<string, unknown> | null | undefined)?.HttpRootDomainMarks
    if (incomingRootMarks && typeof incomingRootMarks === 'object' && !Array.isArray(incomingRootMarks)) {
      const cleanRoots: Record<string, string> = {}
      Object.entries(incomingRootMarks as Record<string, unknown>).forEach(([ide, root]) => {
        if (ide && typeof root === 'string' && root.trim() !== '') cleanRoots[ide] = root.trim()
      })
      pendingRootDomainMarks = cleanRoots
      applyPendingRootDomainMarks()
    }

    // 回包为空 ⇒ 本地有值则保留、本地也空才落默认
    for (const { f, v } of localPorts) {
      const cur = (webTaskConf as unknown as Record<string, unknown>)[f]
      if (typeof cur === 'string' && cur.trim() !== '') continue
      ;(webTaskConf as unknown as Record<string, unknown>)[f] =
          (typeof v === 'string' && v.trim() !== '') ? v : portDefaults[f]
    }

    // 2026-10-24 爬虫深度兜底：本地值无效（历史被零值回包覆盖的存量 0）时回落默认 3
    webTaskConf.AutoCrawlDepth = normalizeAutoCrawlDepth(webTaskConf.AutoCrawlDepth)

    console.log('[webScanTaskDefConf] 配置已更新（响应式保持）')
  } catch (e) {
    console.error('解析失败:', e, jsonData)
  }
}

// ============================================================
// 权限标记回填（2026-10-15）
// ============================================================
// 标记存在任务配置的 `HttpAuthzMarks`（键=数据包标识 IdeTraffic，值='high'/'low'），
// 由「扫描URL」表格右键「标记」写入、collectAllPageData 采集。
//
// 为什么需要 pending：**行与配置的到达顺序不保证**（被动流量列表是控制器分批推来的，
// 编辑任务时配置可能先到、行后到）。故配置一到就先记在待应用表里，之后每来一批行都补应用一次；
// 标记按 IdeTraffic 匹配 → 重复应用幂等。
let pendingAuthzMarks: Record<string, string> = {}

function applyPendingAuthzMarks(): void {
  const keys = Object.keys(pendingAuthzMarks)
  if (!keys.length) return
  HttpTaskListTableData.value.forEach((row) => {
    const role = pendingAuthzMarks[row.IdeTraffic]
    if (role === 'high' || role === 'low') row.AuthzMark = role
  })
}

// 根域名标记回填（2026-10-21）
// ============================================================
// 标记存在任务配置的 `HttpRootDomainMarks`（键=数据包标识 IdeTraffic，值=站点根路径，如 "/pass/"），
// 由「扫描URL」表格右键「标记为根域名」写入、collectAllPageData 采集。
// 与权限标记同一套 pending 机制：行与配置到达顺序不保证，先记待应用表、每批行到达后补应用（幂等）。
let pendingRootDomainMarks: Record<string, string> = {}

function applyPendingRootDomainMarks(): void {
  const keys = Object.keys(pendingRootDomainMarks)
  if (!keys.length) return
  HttpTaskListTableData.value.forEach((row) => {
    const root = pendingRootDomainMarks[row.IdeTraffic]
    if (typeof root === 'string' && root !== '') {
      row.RootDomainMark = true
      row.RootPath = root
    }
  })
}

//启动被动流量监听是否成功 ok = true成功
function webScanTaskStartListen(jsonData: unknown, TaskIde: string, ok: boolean): void {
  try {
    const msg = typeof jsonData === 'string'
        ? (JSON.parse(jsonData) as Record<string, unknown>)
        : (jsonData as Record<string, unknown>)
    // 加这个校验：只处理属于本实例的消息
    console.log('[TaskIde !== webTaskConf.TaskIde]', TaskIde, webTaskConf.TaskIde)

    if (TaskIde && TaskIde !== webTaskConf.TaskIde) return

    // 收到控制器/扫描节点的结果 ⇒ 退出"进行中"（2026-10-19 防连点），按钮恢复可点
    endListenBusy()

    if (msg.success === false || ok === false) {
      listenStatus.value = false
      listenMsg.value    = (msg.message as string) || t('NewWebTask.ListenFailed')
      isListening.value  = false
      $alert.error('Error', (msg.message as string) + (msg.error as string), 15000)
      printActionResult(false, t('NewWebTask.StartListen'))
    } else {
      listenStatus.value = true
      listenMsg.value    = (msg.data as string) || t('NewWebTask.ListenOk')
      isListening.value  = true
      printActionResult(true, t('NewWebTask.StartListen'))
      // 系统代理提示（2026-10-15 引入；2026-10-17 改为"只提示、不代填"）：扫描节点探测到
      // HTTP_PROXY / 系统代理时，这里只提示用户"下游代理可能会走这个代理出口"，
      // **不再**把它写进「被动流量代理设置」（该输入框只由用户自己决定，见 applySystemProxyNotice）。
      applySystemProxyNotice(msg)
    }
  } catch (e) {
    console.error('[web扫描任务]解析失败:', e, jsonData)
    endListenBusy()
    listenStatus.value = false
    listenMsg.value    = '监听异常'
  }
}

// ============================================================
// ===== 系统代理提示（2026-10-15 引入；2026-10-17 改为"只提示、不代填"）=====
// ============================================================
// 扫描节点在启动被动监听时会探测本机系统代理（HTTP_PROXY / HTTPS_PROXY / ALL_PROXY /
// Windows 注册表 Internet Settings），并把结果放进 `newWebTaskStartListenSuccess` 回包的
// `SystemProxy` 字段。这里负责**提示**用户：
//   「检测到您设置了系统代理或环境变量代理 HTTP_PROXY，在 MITM 抓包过程中
//     下游代理可能会走这个代理出口」。
//
// 2026-10-17 用户明确要求**取消自动填入**：旧实现在 `AutoFilled===true` 时把探测到的系统代理
// 写进「被动流量代理设置」输入框 —— 那个输入框是"用户想让下游走哪个代理"的意图表达，
// 机器上碰巧存在的系统代理不是这个意图；代填还会被 collectAllPageData 采集进任务配置长期保存。
// ★更硬的理由（用户点名）：抓包时用户本来就应该把系统代理设成本 MITM 的 ip:端口，
// 此时代填 = 下游代理指向 MITM 自己 ⇒ **回环**。
// 现在**不再写** `webTaskConf.CaptureDownProxyAddress`（回归用户手填 / 留空直连）。
//
// 例外：`IsSelfMitm===true`（探测到的代理端口 == 本任务 MITM 监听端口）⇒ 用户刻意把系统代理
// 指向本 MITM 才能抓到包，这是抓包的前提，属正常操作，**不提示**。
//
// 回包来源见扫描节点 `scanFun/SystemProxy.go` 与 `scanFun/mitmProxyClient.go` 的 MitmStart。
interface SystemProxyPayload {
  Detected:    boolean
  Address:     string
  EnvName:     string
  Source:      string
  IsSelfMitm:  boolean
}

// 系统代理提示去重：按「环境变量名|地址」只弹一次（同一 GUI 会话内多次启动监听、或多个任务都用
// 同一台节点机器时不再重复打扰）；地址变化 ⇒ 允许再次提示。
let lastSystemProxyTipKey = ''

function applySystemProxyNotice(msg: Record<string, unknown>): void {
  const sp = msg.SystemProxy as SystemProxyPayload | undefined
  if (!sp || sp.Detected !== true) return

  const addr = (sp.Address || '').trim()
  if (!addr) return

  // 探测到的代理就是本任务 MITM 的监听端口 ⇒ 抓包的必要前提，不提示（也不再走日志通道）
  if (sp.IsSelfMitm === true) return

  const tipKey = `${sp.EnvName || sp.Source}|${addr}`
  if (tipKey === lastSystemProxyTipKey) return
  lastSystemProxyTipKey = tipKey

  // 用户诉求原话：明确告诉他"检测到您设置了系统代理或环境变量代理 http_proxy，
  // 在 MITM 抓包的过程中下游代理可能会走这个代理出口"。
  // 来源标签走语言包（Windows 注册表探测不到环境变量名，需给一个人话标签）。
  const envLabel = sp.EnvName
      || t(sp.Source === 'windows-registry'
          ? 'NewWebTask.SystemProxySrcWinReg'
          : 'NewWebTask.SystemProxySrcSystem')
  const body = t('NewWebTask.SystemProxyTip', {
    env:  envLabel,
    addr: addr,
  })
  $alert.warning(t('NewWebTask.SystemProxyTipTitle'), body, 30000)
  // 同时进状态栏「重要日志」通道（走 Log ⇒ TipsInfo1/TipsInfo2，见 js/tools.ts 契约）
  Log(t('NewWebTask.SystemProxyTipTitle'), body, 1)
}

//HttpAddUrl添加Url
//jsonData  收到的jsondata数据
//sendToReplayMod 是否发送到重放模块,true=发送到重放模块
function HttpAddUrl(jsonData: unknown, sendToReplayMod: boolean): void {
  try {
    const data = typeof jsonData === 'string'
        ? (JSON.parse(jsonData) as { UrlData?: Array<Record<string, unknown>> })
        : (jsonData as { UrlData?: Array<Record<string, unknown>> })
    let count = 0
    // 安全判断
    if (!data || !Array.isArray(data.UrlData)) return

    data.UrlData.forEach((item) => {
      const traffic: HttpTrafficRow = {
        TaskIde:    item.TaskIde    as string,  //任务Ide
        IdeTraffic: item.IdeTraffic as string,
        Domain:     item.Domain     as string,
        URL:        item.URL        as string,
        TLS:        'HTTP',
        Selected:   false,
        Title:      '',
        Method:     'GET',
        ReqMIME:    '',
        ResMIME:    '',
        ResultCode: '0',
        StatusCode: null,
        RemoteIp:   '',
        IsRequestSuccess:    true,
        Proto:               'HTTP/1.1',
        RequestLength:       0,
        ResponseLength:      0,
        RequestHeadersRaw:   '',
        RequestBody:         '',
        ResponseHeadersRaw:  '',
        ResponseBody:        '',
        IsRequestModified:   false,
        IsResponseModified:  false,
        ElapsedMs:           0,
        RequestAt:           item.RequestAt as number || 0, // 请求发起时间（Unix 毫秒）——底部状态栏「最后请求」
        RawRequestOriginal:  '',
        RawResponseOriginal: '',
      }

      if (traffic.Domain.toLowerCase().includes('https://')) {
        traffic.TLS = 'HTTPS'
      }

      // 不打印原始流量数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
      if (webTaskConf.TaskIde === traffic.TaskIde) { //用户可能打开多个新建任务,必须任务Ide一致才添加进来
        if (traffic.Domain !== '') {
          count++
          traffic._rowIndex = (HttpTaskListTableData.value?.length ?? 0) + 1  // 行号
          HttpTaskListTableData.value.push(traffic) // 加入表格
        }
      }
    })

    applyPendingAuthzMarks() // 2026-10-15：批量导入后补应用任务里存的权限标记
    applyPendingRootDomainMarks() // 2026-10-21：同样补应用任务里存的根域名标记
    Log(`批量导入完成，共导入 ${count} 条`, '', 0)
  } catch (e) {
    console.error('[web扫描任务]解析被动代理流量数据错误:', e, jsonData)
  }
}

//HTTP被动代理流量解析
//jsonData  收到的jsondata数据
//sendToReplayMod 是否发送到重放模块,true=发送到重放模块
function HttpForwardTraffic(jsonData: unknown, sendToReplayMod: boolean): void {
  try {
    // 不打印原始流量数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
    const traffic = typeof jsonData === 'string'
        ? (JSON.parse(jsonData) as HttpTrafficRow)
        : (jsonData as HttpTrafficRow)
    if (!traffic || !traffic.IdeTraffic) return
    if (traffic.TaskIde === webTaskConf.TaskIde) { //必须是当前任务才添加流量数据包
      traffic._rowIndex = (HttpTaskListTableData.value?.length ?? 0) + 1  // 加这一行
      HttpTaskListTableData.value.push(traffic)
      applyPendingAuthzMarks() // 2026-10-15：行后到时补应用任务里存的权限标记
      applyPendingRootDomainMarks() // 2026-10-21：行后到时补应用任务里存的根域名标记
      if (sendToReplayMod === true) { //需要发送数据到重放模块
        eventBus.emit('newTask:sendToReplayHTTP', traffic)
      }
    }
  } catch (e) {
    console.error('[web扫描任务]解析被动代理流量数据错误:', e, jsonData)
  }
}

//websocket被动代理流量解析
function WebsocketForwardTraffic(jsonData: unknown): void {
  try {
    // 不打印原始流量数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
    const traffic = typeof jsonData === 'string'
        ? (JSON.parse(jsonData) as WebsocketRow)
        : (jsonData as WebsocketRow)
    if (!traffic || !traffic.IdeTraffic) return
    if (webTaskConf.TaskIde === traffic.TaskIde) {
      WebsocketTaskListTableData.value.push(traffic)
    }
  } catch (e) {
    console.error('[WebSocket解析错误]:', e, jsonData)
  }
}

//SSE被动代理流量解析
function SSEForwardTraffic(jsonData: unknown): void {
  try {
    // 不打印原始流量数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
    const traffic = typeof jsonData === 'string'
        ? (JSON.parse(jsonData) as SSERow)
        : (jsonData as SSERow)
    if (!traffic || !traffic.IdeTraffic) return
    if (webTaskConf.TaskIde === traffic.TaskIde) {
      SSETaskListTableData.value.push(traffic)
    }
  } catch (e) {
    console.error('[SSE解析错误]:', e, jsonData)
  }
}

//启动被动流量停止监听 ok = true成功
function webScanTaskStopListen(jsonData: unknown, TaskIde: string, ok: boolean): void {
  try {
    const msg = typeof jsonData === 'string'
        ? (JSON.parse(jsonData) as Record<string, unknown>)
        : (jsonData as Record<string, unknown>)
    //加这个校验
    if (TaskIde && TaskIde !== webTaskConf.TaskIde) return

    // 收到停止结果 ⇒ 退出"进行中"（2026-10-19 防连点）
    endListenBusy()

    if (msg.success === false || ok === false) {
      $alert.error('Error', (msg.message as string) + (msg.error as string), 15000)
      printActionResult(false, t('NewWebTask.StopListenFailed'))
      // ★ 2026-11-26 用户报障修复：停止失败**必须**把按钮复位。
      //   旧实现只在成功分支改 isListening，失败分支既不置 false 也不清 listenStatus
      //   ⇒ 按钮永远停在「停止监听」，再点还是发停止、还是失败，用户既停不掉也启不了，
      //     只能重启 GUI。节点的实例是否真的还在，由后端按端口兜底释放（见
      //     scanFun/StopMITMByTaskIde）；GUI 这边的职责是"不要让界面卡死"。
      isListening.value  = false
      listenStatus.value = null
      listenMsg.value    = t('NewWebTask.StopListenUnknown')
    } else {
      isListening.value  = false
      listenStatus.value = null
      listenMsg.value    = (msg.data as string) || t('NewWebTask.StopListenOk')
      printActionResult(true, t('NewWebTask.StopListenOk'))
    }
  } catch (e) {
    console.error('[web扫描任务]解析失败:', e, jsonData)
    endListenBusy()
    listenStatus.value = false
    listenMsg.value    = '监听异常'
  }
}

//扫描节点断开Tcp连接处理
function webScanNodeDisTaskStopListen(taskIde: string): void {
  if (taskIde === webTaskConf.TaskIde) {
    endListenBusy() // 节点掉线 ⇒ 启动/停止不可能再有回包，按钮必须放行（2026-10-19）
    isListening.value  = false
    listenStatus.value = null
    printActionResult(true, t('NewWebTask.StopListenOk'))
  }
}




/**
 * 扫描引擎默认选中第一个在线节点（2026-10-20）。
 *
 * 「被动流量端口监听设置」的扫描引擎下拉不再提供“请选择扫描引擎”空项：节点清单异步到达、
 * 或编辑任务载入后 SelectedEngine 为空时，直接落到第一个节点；已选节点已离线/被移除时也回落，
 * 避免下拉框显示空白。节点清单为空（控制器断线/尚无在线节点）时保持原值，等下一次推送再补。
 */
function ensureSelectedEngine(): void {
  const nodes = webTaskConf.ScanNodeArr || []
  if (nodes.length === 0) return
  const current = String(webTaskConf.SelectedEngine || '')
  if (current && nodes.some((n) => n?.NodeUUID === current)) return
  webTaskConf.SelectedEngine = nodes[0].NodeUUID
}

// ============================================================
// ===== 收到JSON数据时，解析并更新整个 webTaskConf ===========
// ============================================================
function WebTaskSetDataJson(jsonData: Record<string, unknown>): void {
  // ★ 端口/代理类字段的"空值不覆盖"规则（2026-10-15，与 webScanTaskDefConf 同源）：
  //   `?? 默认值` 只挡 undefined/null，挡不住空串 —— 一旦控制器推来空串就会把用户已填值清掉。
  //   这里统一用"非空才写"的口径，保留本地已有值。
  const assignNonEmptyStr = (key: string, fallback = ''): void => {
    const v = jsonData[key]
    if (typeof v === 'string' && v.trim() !== '') {
      ;(webTaskConf as unknown as Record<string, unknown>)[key] = v
    } else if (!(webTaskConf as unknown as Record<string, unknown>)[key]) {
      ;(webTaskConf as unknown as Record<string, unknown>)[key] = fallback
    }
  }
  // WebTaskSetDataJson 里缺少这一行
  webTaskConf.TaskIde                  = (jsonData.TaskIde                  as string)  ?? ''
  // 被动流量下游代理 / 安全测试代理 / 扫描节点端口：空串一律不覆盖（用户可能刚清空正准备重填，
  // 也可能刚填写就被空回包冲掉——两种都要保住本地值）
  assignNonEmptyStr('CaptureDownProxyAddress')
  assignNonEmptyStr('SecTestProxyAddress')
  assignNonEmptyStr('ScanNodeMitmProxyPort', '8890')
  webTaskConf.MitmProxyAuthUser        = (jsonData.MitmProxyAuthUser        as string)  ?? ''
  webTaskConf.MitmProxyAuthPass        = (jsonData.MitmProxyAuthPass        as string)  ?? ''
  webTaskConf.ScanNodeArr              = Array.isArray(jsonData.ScanNodeArr) && (jsonData.ScanNodeArr as ScanNode[]).length > 0
      ? jsonData.ScanNodeArr as ScanNode[]
      : webTaskConf.ScanNodeArr // 2026-09-09：保存时已不入库节点列表，配置为空时保留现有（GetSetConfig 会推送最新）
  // 2026-10-20：编辑任务时还原已保存的扫描引擎（此前该字段被丢弃，重新保存还要用户重选一次节点）；
  // 空值不覆盖本地选择，随后由 ensureSelectedEngine 补“默认第一个在线节点”。
  const incomingEngine = String((jsonData.SelectedEngine as string) ?? '').trim()
  if (incomingEngine) webTaskConf.SelectedEngine = incomingEngine
  ensureSelectedEngine()
  webTaskConf.DefMatchReplacementRules = Array.isArray(jsonData.DefMatchReplacementRules)? jsonData.DefMatchReplacementRules as MatchReplacementRule[] : []
  webTaskConf.DefDomainListBlackWhite  = Array.isArray(jsonData.DefDomainListBlackWhite) ? jsonData.DefDomainListBlackWhite  as DomainItem[]           : []
  webTaskConf.HostsContent             = (jsonData.HostsContent             as string)  ?? ''
  webTaskConf.SkipScanDomainIP         = (jsonData.SkipScanDomainIP         as string)  ?? ''
  webTaskConf.GlobalCookies               = (jsonData.GlobalCookies               as string)  ?? ''
  webTaskConf.DefaultCustomProtocolHeader = (jsonData.DefaultCustomProtocolHeader as string)  ?? ''
  webTaskConf.ScanPriority             = (jsonData.ScanPriority             as string)  ?? 'medium'
  webTaskConf.ScanConcurrency          = (jsonData.ScanConcurrency          as number)  ?? 10
  // 2026-10-21 新增：智能调节线程——旧任务/旧控制器 JsonText 无此字段时回退默认（**开启**）
  webTaskConf.SmartThreadAdjust        = (jsonData.SmartThreadAdjust         as boolean) ?? true
  // 2026-10-22 网站指纹过滤：空/undefined = 跟随节点配置；主动探测默认 true
  webTaskConf.FingerprintFilterMode    = (jsonData.FingerprintFilterMode     as string)  ?? ''
  webTaskConf.FingerprintActiveProbe   = (jsonData.FingerprintActiveProbe    as boolean) ?? true
  // 2026-11-22 版本匹配：旧任务/旧控制器 JsonText 无此字段时回退默认（**开启**）
  webTaskConf.EnableCveLibMatch        = (jsonData.EnableCveLibMatch         as boolean) ?? true
  webTaskConf.SiteLang                 = (jsonData.SiteLang                  as string)  ?? '' //2026-10-24 网站语言（''=自动识别）
  webTaskConf.RetryCount               = (jsonData.RetryCount               as number)  ?? 3
  webTaskConf.Timeout                  = (jsonData.Timeout                  as number)  ?? 30
  webTaskConf.PageEncoding             = (jsonData.PageEncoding             as string)  ?? 'Auto'
  // 2026-09-09：EncodingGroups 属 GUI 显示数据（保存时已不入库）——仅当配置携带了非空清单才覆盖，
  // 否则保留 onMounted 阶段 getEncodingType 拉取的默认分组
  if (Array.isArray(jsonData.EncodingGroups) && (jsonData.EncodingGroups as unknown[]).length > 0) {
    webTaskConf.EncodingGroups = jsonData.EncodingGroups as typeof webTaskConf.EncodingGroups
  }
  webTaskConf.RefreshCookie            = (jsonData.RefreshCookie            as boolean) ?? false
  webTaskConf.TaskName                 = (jsonData.TaskName                 as string)  ?? ''
  webTaskConf.TaskRemark               = (jsonData.TaskRemark               as string)  ?? ''
  webTaskConf.extensionShowEnabled     = false // ← 新增：是否启用t('NewWebTask.ShowOnly')扩展名过滤
  webTaskConf.extensionHideEnabled     = false // ← 新增：是否启用t('NewWebTask.Hide')扩展名过滤
  // 2026-09-20 自动化爬虫：旧任务 JsonText 无此字段时回退默认（关闭 / 深度3）
  webTaskConf.EnableAutoCrawl          = (jsonData.EnableAutoCrawl             as boolean) ?? false
  // 2026-10-29 主机发现端口启用爬虫：旧任务 JsonText 无此字段时回退关闭
  webTaskConf.HostPortCrawl            = (jsonData.HostPortCrawl               as boolean) ?? false
  webTaskConf.AutoCrawlDepth           = (jsonData.AutoCrawlDepth              as number)  ?? 3
  // 2026-10-23 爬虫结果统计回填（控制器随爬虫结果落库回写）：高级设置页展示"上次爬取结果"
  webTaskConf.AutoCrawlVisited         = (jsonData.AutoCrawlVisited            as number)  ?? 0
  webTaskConf.AutoCrawlAccepted        = (jsonData.AutoCrawlAccepted           as number)  ?? 0
  webTaskConf.AutoCrawlFailed          = (jsonData.AutoCrawlFailed             as boolean) ?? false
  webTaskConf.AutoCrawlReason          = (jsonData.AutoCrawlReason             as string)  ?? ''
  webTaskConf.AutoCrawlAt              = (jsonData.AutoCrawlAt                 as string)  ?? ''
  webTaskConf.ISMultiNodeScan          = (jsonData.ISMultiNodeScan               as boolean)  ?? false  //默认不启用多节点分布扫描
  webTaskConf.IsIncrementalScan          = (jsonData.IsIncrementalScan               as boolean)  ?? false  //默认不启用增量扫描
  // 2026-09-10 新增：随机分配扫描节点 / 启用POC扫描——旧任务 JsonText 无此字段时回退默认（随机分配=开、POC扫描=开）
  webTaskConf.RandomAssignScanNode     = (jsonData.RandomAssignScanNode          as boolean)  ?? true
  webTaskConf.EnablePocScan            = (jsonData.EnablePocScan                 as boolean)  ?? true
  // 2026-10-09 新增：实时匹配敏感信息——旧任务 JsonText 无此字段时回退默认（**关闭**）
  webTaskConf.RealtimeSensitiveMatch   = (jsonData.RealtimeSensitiveMatch        as boolean)  ?? false
  webTaskConf.VulnTemplateCalc = (jsonData.VulnTemplateCalc as VulnTemplateCalc) ?? {
        TemplateIde: '',
        SearchKey: '',
        CalcVulnResult: [],
        SelectionHistory: [],
      }


  // 漏洞模板：还原任务保存的模板标识与历史扫描规则（编辑模式必备，供 TaskSettings2Tab 判定模板是否已被删除）
  if (jsonData.TemplateIde !== undefined && jsonData.TemplateIde !== null) {
    webTaskConf.TemplateIde = jsonData.TemplateIde as string
  }
  if (Array.isArray(jsonData.SelectionHistory)) {
    webTaskConf.SelectionHistory = jsonData.SelectionHistory as unknown[]
  }

  // 漏洞模版：根据 SelectedVulnIdsAdd 还原勾选状态
  const vulnTemplates = settings2TabRef.value?.vulnTemplates
  if (Array.isArray(jsonData.SelectedVulnIds) && vulnTemplates) {
    const idSet = new Set(jsonData.SelectedVulnIds)

    vulnTemplates.forEach(v => {
      v.selected = idSet.has(v.id)
    })
  }

  // 2026-09-10：FilterSettings 默认值收归 GUI——不再从任务配置回灌。
  // 此前控制器下发的配置携带全 false 的 FilterSettings（入库瘦身后的零值序列化），
  // 覆盖本地默认值后过滤器把全部数据包隐藏，编辑任务时 HTTP 协议列表恒为空。
  // 过滤器状态仅存活于本组件（用户手动调整 onApplyFilter），保存/加载均不持久化。
}

// ---- 代理模式说明改为任务设置页的「气球提示」----
// 原先这里 watch ProxyMode 弹 $alert.info，但 tipsMap 里没有 shared（共享管道部署）这一项，
// 选中它时弹出一个内容为空的弹窗；且公网部署已下线。现由 TaskSettings1Tab.vue 的
// mode-tip 内联气球提示承担，随模式切换即时更新，不再弹窗打断。

// ---- 切换到高级设置 tab 时刷新审计包列表（代码审计规则已移至左侧树全局面板 2026-08-30）----
// ---- 切换到拦截数据包 tab 时刷新编辑器布局（v-show 常驻的 CodeMirror 需手动 refresh，2026-09-29）----
watch(
    () => activeMainTab.value,
    (tab) => {
      if (tab === 'settings4' && settings4TabRef.value?.refresh) {
        settings4TabRef.value.refresh()
      }
      if (tab === 'intercept' && interceptTabRef.value?.refresh) {
        interceptTabRef.value.refresh()
      }
    }
)

// ============================================================
// ===== 编辑任务：扫描URL加载进度 / 超时 / 诊断（2026-10-22）=====
// ============================================================
// 背景（用户报障）：编辑任务时扫描URL列表"突然空了"，无法判断是
//   ① 控制器还在从磁盘读（任务大/文件多）；② 配置里本来就没勾选；
//   ③ 配置里有 N 条但数据包文件已经丢了。
// 现在控制器会发 packDetailsStart/Progress/End 三帧（含 expected/got/missing），
// GUI 用顶部横幅显示进度；超时或为空时明确弹窗并写日志。
type PackDetailsPhase = 'idle' | 'loading' | 'done' | 'warn'

const packDetails = reactive({
  visible: false,
  loading: false,
  phase: 'idle' as PackDetailsPhase,
  stage: 'config',
  sawStart: false,
  httpGot: 0,
  httpExpected: -1,
  wsGot: 0,
  wsExpected: -1,
  sseGot: 0,
  sseExpected: -1,
  elapsedSec: 0,
  finalKey: '',
  finalParams: {} as Record<string, unknown>,
})

let packDetailsStartedAt = 0
let packDetailsOverallTimer: ReturnType<typeof setTimeout> | null = null
let packDetailsIdleTimer: ReturnType<typeof setTimeout> | null = null
let packDetailsTickTimer: ReturnType<typeof setInterval> | null = null

function clearPackDetailsTimers(): void {
  if (packDetailsOverallTimer) { clearTimeout(packDetailsOverallTimer); packDetailsOverallTimer = null }
  if (packDetailsIdleTimer) { clearTimeout(packDetailsIdleTimer); packDetailsIdleTimer = null }
  if (packDetailsTickTimer) { clearInterval(packDetailsTickTimer); packDetailsTickTimer = null }
}

function packDetailsGotTotal(): number {
  return packDetails.httpGot + packDetails.wsGot + packDetails.sseGot
}

function packDetailsExpectedTotal(): number {
  return Math.max(0, packDetails.httpExpected) +
      Math.max(0, packDetails.wsExpected) +
      Math.max(0, packDetails.sseExpected)
}

const packDetailsText = computed<string>(() => {
  if (packDetails.phase === 'loading') {
    if (!packDetails.sawStart && packDetails.stage === 'config') {
      return t('NewWebTask.PackDetails.LoadingConfig', { sec: packDetails.elapsedSec })
    }
    if (packDetails.httpExpected >= 0) {
      return t('NewWebTask.PackDetails.Loading', {
        httpGot: packDetails.httpGot,
        httpExpected: packDetails.httpExpected,
        wsGot: packDetails.wsGot,
        wsExpected: Math.max(0, packDetails.wsExpected),
        sseGot: packDetails.sseGot,
        sseExpected: Math.max(0, packDetails.sseExpected),
        sec: packDetails.elapsedSec,
      })
    }
    return t('NewWebTask.PackDetails.LoadingUnknown', {
      got: packDetailsGotTotal(),
      sec: packDetails.elapsedSec,
    })
  }
  if (packDetails.finalKey) {
    return t(packDetails.finalKey, packDetails.finalParams)
  }
  return ''
})

function startPackDetailsProgress(): void {
  clearPackDetailsTimers()
  packDetailsStartedAt = Date.now()
  Object.assign(packDetails, {
    visible: true,
    loading: true,
    phase: 'loading',
    stage: 'config',
    sawStart: false,
    httpGot: 0,
    httpExpected: -1,
    wsGot: 0,
    wsExpected: -1,
    sseGot: 0,
    sseExpected: -1,
    elapsedSec: 0,
    finalKey: '',
    finalParams: {},
  })
  packDetailsTickTimer = setInterval(() => {
    packDetails.elapsedSec = Math.max(0, Math.floor((Date.now() - packDetailsStartedAt) / 1000))
  }, 500)
  // 新控制器会发 End；这里只是兜底（大任务读取可能超过 2 分钟时仍会明确提示）。
  packDetailsOverallTimer = setTimeout(() => finishPackDetails('timeout'), 300_000)
  // 旧控制器没有 Start/End：15 秒内没有任何帧 → 明确提示"没获取到"，不再让用户干等。
  packDetailsIdleTimer = setTimeout(() => {
    if (!packDetails.sawStart && packDetailsGotTotal() === 0) finishPackDetails('timeout')
  }, 15_000)
}

function applyPackDetailsProgress(data: Record<string, unknown>): void {
  const num = (v: unknown, fallback: number): number =>
      typeof v === 'number' && Number.isFinite(v) ? v : fallback
  packDetails.stage = String(data.Stage || packDetails.stage || 'config')
  packDetails.httpExpected = num(data.HttpExpected, packDetails.httpExpected)
  packDetails.wsExpected = num(data.WsExpected, packDetails.wsExpected)
  packDetails.sseExpected = num(data.SseExpected, packDetails.sseExpected)
  packDetails.httpGot = num(data.HttpGot, packDetails.httpGot)
  packDetails.wsGot = num(data.WsGot, packDetails.wsGot)
  packDetails.sseGot = num(data.SseGot, packDetails.sseGot)
}

function onPackDetailsStart(data: Record<string, unknown>): void {
  // Start 到达 ⇒ 控制器支持新协议，不再用"15 秒无帧"兜底（磁盘读取可能很久）。
  packDetails.sawStart = true
  if (packDetailsIdleTimer) { clearTimeout(packDetailsIdleTimer); packDetailsIdleTimer = null }
  applyPackDetailsProgress(data)
}

function resetPackDetailsIdleFallback(): void {
  if (packDetails.sawStart) return // 新协议由 End 收尾
  if (packDetailsIdleTimer) clearTimeout(packDetailsIdleTimer)
  // 旧控制器：连续 4 秒没有新帧就认为本轮已经发完（避免永远停在"加载中"）。
  packDetailsIdleTimer = setTimeout(() => finishPackDetails('idle'), 4000)
}

function bumpPackDetails(kind: 'http' | 'ws' | 'sse'): void {
  if (!packDetails.loading) return
  if (kind === 'http') packDetails.httpGot++
  else if (kind === 'ws') packDetails.wsGot++
  else packDetails.sseGot++
  resetPackDetailsIdleFallback()
}

function finishPackDetails(reason: 'end' | 'idle' | 'timeout' | 'send-failed', data?: Record<string, unknown>): void {
  clearPackDetailsTimers()
  packDetails.loading = false
  const num = (v: unknown, fallback: number): number =>
      typeof v === 'number' && Number.isFinite(v) ? v : fallback

  const httpGot = num(data?.HttpGot, packDetails.httpGot)
  const wsGot = num(data?.WsGot, packDetails.wsGot)
  const sseGot = num(data?.SseGot, packDetails.sseGot)
  const httpExp = num(data?.HttpExpected, packDetails.httpExpected)
  const wsExp = num(data?.WsExpected, packDetails.wsExpected)
  const sseExp = num(data?.SseExpected, packDetails.sseExpected)
  const totalGot = httpGot + wsGot + sseGot
  const totalExp = Math.max(0, httpExp) + Math.max(0, wsExp) + Math.max(0, sseExp)
  const errText = data?.Error ? String(data.Error) : ''

  packDetails.elapsedSec = Math.max(0, Math.floor((Date.now() - packDetailsStartedAt) / 1000))
  packDetails.finalParams = {}

  if (reason === 'send-failed') {
    packDetails.phase = 'warn'
    packDetails.finalKey = 'NewWebTask.PackDetails.SendFailed'
  } else if (errText) {
    packDetails.phase = 'warn'
    packDetails.finalKey = 'NewWebTask.PackDetails.Error'
    packDetails.finalParams = { error: errText }
  } else if (reason === 'timeout') {
    packDetails.phase = 'warn'
    packDetails.finalKey = 'NewWebTask.PackDetails.Timeout'
    packDetails.finalParams = { http: httpGot, ws: wsGot, sse: sseGot, sec: packDetails.elapsedSec }
  } else if (totalExp > 0 && totalGot === 0) {
    packDetails.phase = 'warn'
    packDetails.finalKey = 'NewWebTask.PackDetails.Empty'
    packDetails.finalParams = {
      task: webTaskConf.TaskIde,
      expected: totalExp,
      httpExpected: Math.max(0, httpExp),
      wsExpected: Math.max(0, wsExp),
      sseExpected: Math.max(0, sseExp),
    }
  } else if (totalExp > 0 && totalGot < totalExp) {
    packDetails.phase = 'warn'
    packDetails.finalKey = 'NewWebTask.PackDetails.Partial'
    packDetails.finalParams = {
      http: httpGot, httpExpected: Math.max(0, httpExp),
      ws: wsGot, wsExpected: Math.max(0, wsExp),
      sse: sseGot, sseExpected: Math.max(0, sseExp),
      missing: totalExp - totalGot,
    }
  } else if (!packDetails.sawStart && reason === 'idle') {
    packDetails.phase = 'done'
    packDetails.finalKey = 'NewWebTask.PackDetails.NoEnd'
    packDetails.finalParams = { http: httpGot, ws: wsGot, sse: sseGot }
  } else {
    packDetails.phase = 'done'
    packDetails.finalKey = 'NewWebTask.PackDetails.Loaded'
    packDetails.finalParams = { http: httpGot, ws: wsGot, sse: sseGot, sec: packDetails.elapsedSec }
  }

  const text = packDetailsText.value
  if (packDetails.phase === 'warn') {
    console.warn('[扫描URL加载]', text, { taskIde: webTaskConf.TaskIde, reason, httpGot, httpExp, wsGot, wsExp, sseGot, sseExp })
    $alert.warning(t('common.warning'), text, 12000)
  } else {
    console.log('[扫描URL加载]', text, { taskIde: webTaskConf.TaskIde, reason, httpGot, wsGot, sseGot })
    $alert.info(t('common.tip'), text, 5000)
  }
}

function hidePackDetails(): void {
  packDetails.visible = false
}

// ============================================================
// ===== 加载编辑任务数据（编辑模式初始化）====================
// ============================================================
// fetchPacks=false 仅装载任务配置（跳过 GetPackDetails）——初始化守卫会丢弃
// isInitialized=true 之前的 proxyHttpData 回包，数据包拉取必须在接收开关打开后进行
async function loadEditTaskData(taskData: Record<string, unknown>, fetchPacks: boolean = true): Promise<void> {
  EditMode = true
  console.log('加载编辑任务数据:', taskData)
  // 先清空三个流量表格，避免残留其他任务的数据
  HttpTaskListTableData.value      = []
  WebsocketTaskListTableData.value = []
  SSETaskListTableData.value       = []
  // 2026-10-15：权限标记的待应用表也要清（否则上一个任务的标记会套到本次任务同标识的行上）
  pendingAuthzMarks = {}
  // 2026-10-21：根域名标记同理（同标识行在不同任务里含义不同）
  pendingRootDomainMarks = {}

  // 加载任务配置（传深拷贝，避免引用污染）
  WebTaskSetDataJson(JSON.parse(JSON.stringify(taskData)))
  if (!fetchPacks) {
    return
  }
  const result = {
    CommandA: 'GetPackDetails',
    TaskIde:  taskData.TaskIde,
    Data:     {},
  }

  const jsonStr = JSON.stringify(result)
  //获取数据包详情（2026-10-22：加载进度/超时/空结果提示见 startPackDetailsProgress）
  startPackDetailsProgress()
  const sent = await window.api?.TcpSend('MainGui', 'GetPackDetails', '', '', jsonStr)
  if (sent === false) {
    finishPackDetails('send-failed')
  }
}

// ============================================================
// ===== 语言切换 =============================================
// ============================================================
const updateLanguagePack = async (): Promise<void> => {
  const result = await loadTranslations(window.api)
  Object.assign(cn, result)
}

// ---- 订阅TCP连接状态改变 ----
const unbind = tcpBus.onStatusChange((status: { connected?: boolean; reason?: string } | null) => {
  if (!status || typeof status !== 'object') return
  const isConnected = status.connected === true
  if (isConnected === false) {
    endListenBusy() // 与控制器断开 ⇒ 回包不会再来，按钮必须放行（2026-10-19 防连点）
    isListening.value  = false
    listenStatus.value = null
    webTaskConf.ScanNodeArr = []
  }
})

// ============================================================
// ===== 资产收集插件 → 新建Web任务（2026-09-26）=====
// 插件页通过 SDK tss.webTask.sendUrls(urls) 把采集到的 URL 送进来（宿主窗口事件）。
// 本实例暂存并在 TaskIde 就绪（保存任务派发新 TaskIde / 编辑已有任务）后自动走
// AddUrl 注入扫描URL列表（taskUrls 回包 → HttpAddUrl → 表格出现资产行）。
// ============================================================
const pendingAssetUrls   = ref<string[]>([])   // 待导入的资产 URL（去重合并）
const assetImportDone    = ref(false)          // 本轮暂存 URL 是否已全部导入
const assetImporting     = ref(false)          // AddUrl 批量发送中

function onHostWebTaskUrls(e: Event): void {
  // 编辑已有任务时不接收：资产 URL 的目标是「新建」的扫描任务
  if (props.editTaskData) return
  const detail = (e as CustomEvent).detail || {}
  const raw: unknown = detail.urls
  const list = (Array.isArray(raw) ? raw : [raw]).map((u) => String(u || '').trim()).filter(Boolean)
  if (!list.length) return
  const seen = new Set(pendingAssetUrls.value.map((u) => u.toLowerCase()))
  let added = 0
  for (const u of list) {
    if (!seen.has(u.toLowerCase())) { pendingAssetUrls.value.push(u); added++ }
  }
  if (added > 0) {
    assetImportDone.value = false
    $alert.info(t('AssetCollect.Title'), t('NewWebTask.AssetPending', { n: added }), 5000)
    // 已有 TaskIde（任务已保存过）→ 立即导入；新建未保存的等保存后自动导入
    if (webTaskConf.TaskIde) void flushPendingAssetUrls()
  }
}
window.addEventListener('tss-host:webtask-urls', onHostWebTaskUrls)
onUnmounted(() => window.removeEventListener('tss-host:webtask-urls', onHostWebTaskUrls))

/** 把暂存的资产 URL 分批走 AddUrl 注入扫描URL列表（每批最多 200 条，防单帧过大） */
async function flushPendingAssetUrls(): Promise<void> {
  if (assetImporting.value || !webTaskConf.TaskIde || !pendingAssetUrls.value.length) return
  assetImporting.value = true
  try {
    const batch = pendingAssetUrls.value.splice(0, pendingAssetUrls.value.length)
    for (let i = 0; i < batch.length; i += 200) {
      await window.api?.TcpSend('MainGui', 'AddUrl', '', '', JSON.stringify({
        CommandA: 'AddUrl',
        Data: { TaskIde: webTaskConf.TaskIde, AddUrl: batch.slice(i, i + 200).join('\n') },
      }))
    }
    assetImportDone.value = true
  } finally {
    assetImporting.value = false
  }
}

// TaskIde 就绪（保存成功派发新 TaskIde / 编辑模式回填）→ 自动导入暂存的资产 URL
watch(() => webTaskConf.TaskIde, (ide: string) => {
  if (ide && pendingAssetUrls.value.length) void flushPendingAssetUrls()
})

// ---- 订阅TCP数据 ----
function TcpOnReceiveGoData(): void {
  // 'NewWebTask' 是模块名不是 commStr2，改用通配 '*' 接收所有 TCP 帧
  unsubscribeTcp = tcpBus.on(
      '*',
      (
          commStr1: string,
          commStr2: string,
          commStr3: string,
          commStr4: string,
          source:   string,
          data:     unknown
      ) => {
        try {
          if (!data) return
          let strData: string
          const decoder = new TextDecoder('utf-8')
          if (typeof data === 'string') {
            strData = data
          } else if (data instanceof Uint8Array || Array.isArray(data)) {
            strData = decoder.decode(new Uint8Array(data as ArrayBuffer))
          } else {
            return
          }

          // 不打印原始 TCP 帧与指令名（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
          const msg = safeParseMessage(strData) as TcpMessage | null

          if (!msg) return

          switch (msg.CommandA) { //公共配置,任何一个任务列表都可以获取
            case 'GetSetConfig': {
              const confData  = msg.Data as Record<string, unknown> | undefined
              const uuidConf  = confData?.UUIDConf as Record<string, unknown> | undefined
              const guiConf   = uuidConf?.GuiConfig as Record<string, unknown> | undefined
              const nodes     = guiConf?.ScanNodeArr
              webTaskConf.ScanNodeArr   = Array.isArray(nodes) ? (nodes as ScanNode[]) : []
              // 2026-10-20：节点清单异步到达后补默认选中（扫描引擎下拉已无“请选择”空项）
              ensureSelectedEngine()
              GConfig.PageEncoding      = (uuidConf?.PageEncoding as string) ?? 'Auto' //页面编码设置
              const guiNodes            = guiConf?.GuiScanNodeArr
              GConfig.GuiScanNode       = Array.isArray(guiNodes) ? (guiNodes as ScanNode[]) : []
              break
            }
            case 'NewWebTaskConfig': {
              // ---- 提到这里，在 TaskIde 过滤之前处理 ----
              // 只处理：TaskIde 为空（初始推送）OR TaskIde 匹配本任务
              const incomingData    = msg.Data as Record<string, unknown> | undefined
              const incomingTaskIde = (incomingData?.TaskIde as string) ?? (msg.TaskIde ?? '')
              const myTaskIde       = webTaskConf.TaskIde ?? ''
              // 2026-10-22：控制器对"打开新建任务"每次都分配全新草稿 ID，并打 IsNewDraft。
              // SettingFun 的默认配置推送可能先到并把本地 TaskIde 写成旧草稿；此时新 ID 的
              // 回包会被"ID 不匹配"过滤掉，等于白换。故新任务实例必须接受该标记并覆盖。
              const acceptNewDraft = incomingData?.IsNewDraft === true && !props.editTaskData
              if (acceptNewDraft || incomingTaskIde === '' || myTaskIde === '' || incomingTaskIde === myTaskIde) {
                // 换到全新草稿且 ID 确实变了：旧草稿的 URL 行/标记都属于旧 TaskIde，必须清掉，
                // 否则保存时会把旧行 ID 提交给新任务（控制器读不到 → 又变成空列表）。
                if (acceptNewDraft && myTaskIde !== '' && myTaskIde !== incomingTaskIde) {
                  HttpTaskListTableData.value      = []
                  WebsocketTaskListTableData.value = []
                  SSETaskListTableData.value       = []
                  pendingAuthzMarks = {}
                  pendingRootDomainMarks = {}
                }
                if (incomingData) webScanTaskDefConf(incomingData)
                // IsNewDraft 只是响应标记，消费后立即清掉，不进入后续保存。
                if (acceptNewDraft) webTaskConf.IsNewDraft = false
                // 2026-10-21：GetTaskDetails 回包携带当前**在线节点清单**（控制器编辑分支重建）。
                // 回包赋值后补一次默认选中：任务原引擎已离线/不在清单时回落到第一个在线节点，
                // 避免扫描引擎下拉显示空白（用户报障：编辑任务时下拉为空、无法选择）。
                ensureSelectedEngine()

                if (!webTaskConf.ScheduleTask.Type) {
                  webTaskConf.ScheduleTask = structuredClone(toRaw(scheduleTaskCache))
                }
              }
              return  // 处理完直接 return，不再走下面的逻辑
            }
            case 'SaveWebTask-err': //新建Web扫描任务错误
              if (!isInitialized.value) return
              $alert.error('Error', msg.Data as string, 5000)
              break
            case 'SaveTask-suss': //新建Web扫描任务成功
              if (!isInitialized.value) return
              if (msg.TaskIde === webTaskConf.TaskIde) {
                $alert.info('Save Suss', msg.Data as string, 3000)
                // 保存/保存并开始/添加定时任务成功后，把用户预选的代码审计包在后台传给控制器
                // （新建任务时只暂存文件路径，任务有了正式 TaskIde 才上传）
                settings4TabRef.value?.flushPendingAuditUploads?.(typeof msg.TaskIde === 'string' ? msg.TaskIde : undefined)
                if (EditMode === true) { //编辑模式,需要把新建web任务组件关闭
                  setTimeout(() => {
                    emit('closeEditTask', webTaskConf.TaskIde)
                  }, 0)
                  return
                }

                //记录上次用户选择的定时任务
                scheduleTaskCache               = structuredClone(toRaw(webTaskConf.ScheduleTask))
                webTaskConf.TaskIde             = ''
                // 2026-09-12：保存成功后被动代理必已停止（保存前自动关），兜底清掉监听态，
                // 防止停止回包因 TaskIde 已清空被过滤而残留「监听中」
                isListening.value                = false
                listenStatus.value               = null
                endListenBusy() // 任务已保存、监听态已清零 ⇒ 按钮恢复可点（2026-10-19 防连点）
                HttpTaskListTableData.value     = []
                WebsocketTaskListTableData.value = []
                SSETaskListTableData.value      = []
                pendingAuthzMarks = {} // 2026-10-15：任务已保存并清表，权限标记的待应用表同步清空
                pendingRootDomainMarks = {} // 2026-10-21：根域名标记的待应用表同步清空
              }
              break

            case 'forwardToGuiNode': //来自其他Gui转发的数据
              // 不打印原始转发流量（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
              if (msg.Data) HttpForwardTraffic(msg.Data, true)
              break
          }

          // 未初始化完成前，丢弃所有TCP消息 会修改运行状态的指令，必须等初始化完成才能处理
          const listenStateCommands = [
            'newWebTaskStartListenSuccess',
            'newWebTaskStartListenErr',
            'newWebTaskStopListenSuccess',
            'newWebTaskStopListenErr',
            'newWebTaskStopListenTcpDis',
            'proxyHttpData',
            'proxyWebsocketData',
            'proxySSEData',
            'taskUrls',
            'forwardToGuiNode',
            // 编辑任务扫描URL加载事件（2026-10-22）：初始化完成前丢弃，避免误显示进度。
            'packDetailsStart',
            'packDetailsProgress',
            'packDetailsEnd',
          ]
          if (!isInitialized.value && listenStateCommands.includes(msg.CommandA)) {
            return
          }

          if (msg.TaskIde && msg.TaskIde !== webTaskConf.TaskIde) {
            if (webTaskConf.TaskIde !== '') {
              return
            }
          }

          switch (msg.CommandA) {
            case 'newWebTaskStartListenErr':
              if (msg.Data) webScanTaskStartListen(msg.Data, msg.TaskIde ?? '', false)
              break
            case 'newWebTaskStartListenSuccess':
              if (msg.Data) webScanTaskStartListen(msg.Data, msg.TaskIde ?? '', true)
              break
            case 'newWebTaskStopListenErr':
              if (msg.Data) webScanTaskStopListen(msg.Data, msg.TaskIde ?? '', false)
              break
            case 'newWebTaskStopListenTcpDis':
              webScanNodeDisTaskStopListen(commStr1)
              break
            case 'newWebTaskStopListenSuccess':
              if (msg.Data) webScanTaskStopListen(msg.Data, msg.TaskIde ?? '', true)
              break
            case 'installMitmRootCertResult':
              // 自动安装根证书的聚合结果（2026-09-23）：成败都要提示用户
              handleInstallRootCertResult(msg.Data)
              break
            case 'packDetailsStart':
              if (msg.Data) onPackDetailsStart(msg.Data as Record<string, unknown>)
              break
            case 'packDetailsProgress':
              if (msg.Data) applyPackDetailsProgress(msg.Data as Record<string, unknown>)
              break
            case 'packDetailsEnd':
              if (msg.Data) finishPackDetails('end', msg.Data as Record<string, unknown>)
              loadEditTaskProfiles() // URL 加载完成后查该任务域名此前识别的指纹画像（2026-10-24）
              break
            case 'FingerProfileLookup': {
              const pl = (msg.Data as { Profiles?: any[] } | undefined)?.Profiles
              if (Array.isArray(pl)) editProfiles.value = pl
              editProfilesLoading.value = false
              if (editProfilesTimer) { clearTimeout(editProfilesTimer); editProfilesTimer = null }
              break
            }
            case 'proxyHttpData':
              if (msg.Data) {
                HttpForwardTraffic(msg.Data, false)
                if (msg.TaskIde === webTaskConf.TaskIde) bumpPackDetails('http')
              }
              break
            case 'taskUrls':
              if (msg.Data) HttpAddUrl(msg.Data, false)
              break
            case 'proxyWebsocketData':
              if (msg.Data) {
                WebsocketForwardTraffic(msg.Data)
                if (msg.TaskIde === webTaskConf.TaskIde) bumpPackDetails('ws')
              }
              break
            case 'proxySSEData':
              if (msg.Data) {
                SSEForwardTraffic(msg.Data)
                if (msg.TaskIde === webTaskConf.TaskIde) bumpPackDetails('sse')
              }
              break
          }
        } catch (err) {
          console.error('❌ [新建web任务] 消息处理异常:', err)
        }
      }
  )
}

// ============================================================
// ===== 生命周期 =============================================
// ============================================================
onMounted(async () => {
  console.log('[NewWebTask 实例创建] TaskIde:', webTaskConf.TaskIde)
  console.log('[NewWebTask 实例创建] isListening 初始值:', isListening.value)
  console.log('[NewWebTask 实例创建] editTaskData:', props.editTaskData)
  // 先订阅TCP（但此时 isInitialized=false，所有消息会被丢弃）
  TcpOnReceiveGoData()

  // 初始化任务数据（仅装载任务配置，数据包拉取在接收开关打开后进行）
  if (props.editTaskData) {
    await loadEditTaskData(props.editTaskData as Record<string, unknown>, false)
  }

  await updateLanguagePack()

  if (window.api && window.api?.onLanguageChange) {
    window.api?.onLanguageChange(async (_language: string) => {
      await updateLanguagePack()
    })
  }

  // 从主进程获取 [{ group: 'Chinese', types: [...] }, ...]
  const groups = await getEncodingType(['Uint8Array', 'None', 'Hex', 'Latin1'])
  if (groups) {
    webTaskConf.EncodingGroups = groups
  }

  eventBus.on('update:encoding-changed', (newEncoding: string) => {
    GConfig.PageEncoding = newEncoding
    console.log('[重放模块]收到编码切换通知:', newEncoding)
    // 在这里执行你的逻辑，比如刷新列表或重新解码字符串
  })
  console.log('NewWebTask 页面加载完成')

  //  最后一步：所有初始化完成，打开TCP消息接收开关
  isInitialized.value = true

  // 2026-09-08 修复：编辑任务的数据包拉取必须在接收开关打开（isInitialized=true）之后——
  // 此前两次 loadEditTaskData 都在开关打开前发送 GetPackDetails，而初始化守卫会丢弃
  // proxyHttpData 回包，导致编辑任务时 HTTP 协议列表恒为空（无论任务是否有数据包）
  if (props.editTaskData) {
    await loadEditTaskData(props.editTaskData as Record<string, unknown>)
  }

  //获取任务详情,如果任务TaskIde 为空则进行分配
  //2026-10-22：新建任务必须**显式传空**，让控制器每次分配全新草稿 ID。
  //不能传 webTaskConf.TaskIde —— tcpBus 的历史回放可能先送达上一次的
  //NewWebTaskConfig 并把本地 TaskIde 填成旧草稿，那样控制器会走编辑分支，
  //导致新任务复用旧 ID（用户报障根因之一）。
  const result = {
    CommandA: 'GetTaskDetails',
    TaskIde:  props.editTaskData ? webTaskConf.TaskIde : '',
    Data:     {},
  }

  const jsonStr = JSON.stringify(result)

  await window.api?.TcpSend('MainGui', 'GetTaskDetails', '', '', jsonStr)
})

onUnmounted(() => {
  unbind()
  if (unsubscribeTcp) { unsubscribeTcp(); unsubscribeTcp = null }
})

onBeforeUnmount(() => {
  if (listenStatusTimer) clearTimeout(listenStatusTimer)
  if (listenBusyTimer)   clearTimeout(listenBusyTimer)
  clearPackDetailsTimers()
  document.removeEventListener('mousemove', onModalDrag)
  document.removeEventListener('mouseup',   stopModalDrag)
})
</script>

<style src="@/components/css/NewWebTask.css" scoped>
/* ── 编辑任务：此前识别的站点指纹画像卡（2026-10-24，2026-11-22 样式美化） ── */
.edit-finger-card {
  display: flex; flex-direction: column; gap: 10px; padding: 12px 16px; margin-bottom: 4px;
  background: linear-gradient(180deg, var(--tss-card), var(--tss-card));
  border: 1px solid var(--tss-border); border-left: 3px solid var(--tss-primary);
  border-radius: 10px; box-sizing: border-box;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.06);
}
.edit-finger-head { display: flex; align-items: center; gap: 10px; }
.edit-finger-title {
  display: inline-flex; align-items: center; gap: 6px;
  font-weight: 700; font-size: 13.5px; color: var(--tss-fg);
}
.edit-finger-icon { color: var(--tss-primary); }
.edit-finger-count {
  min-width: 20px; height: 18px; padding: 0 6px; display: inline-flex; align-items: center; justify-content: center;
  font-size: 11px; font-weight: 700; border-radius: 9px;
  background: var(--tss-primary); color: #fff;
}
.edit-finger-loading { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--tss-fg-dim); }
.edit-finger-spinner {
  width: 12px; height: 12px; border-radius: 50%;
  border: 2px solid var(--tss-border); border-top-color: var(--tss-primary);
  animation: edit-finger-spin 0.8s linear infinite;
}
@keyframes edit-finger-spin { to { transform: rotate(360deg); } }
.edit-finger-list { display: flex; flex-direction: column; gap: 6px; max-height: 240px; overflow: auto; }
.edit-finger-row {
  display: flex; align-items: center; gap: 12px; padding: 7px 12px;
  border: 1px solid var(--tss-border); border-radius: 8px; flex-wrap: wrap;
  transition: background 0.15s ease, border-color 0.15s ease;
}
.edit-finger-row:hover { background: var(--tss-hover); border-color: var(--tss-primary); }
.edit-finger-domain {
  font-weight: 700; font-size: 13px; min-width: 180px; max-width: 340px;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  font-family: Consolas, 'Courier New', monospace;
}
.edit-finger-state {
  flex: none; font-size: 11px; font-weight: 700; padding: 1px 8px; border-radius: 9px; line-height: 1.6;
}
.edit-finger-state.is-ok { background: #e8f7ee; color: #1c7c33; }
.edit-finger-state.is-empty { background: var(--tss-hover); color: var(--tss-fg-dim); }
.edit-finger-chain { flex: 1; min-width: 260px; }
.edit-finger-empty { flex: 1; font-size: 12px; color: var(--tss-fg-dim); font-style: italic; }
.edit-finger-head .finger-refresh-btn {
  margin-left: auto; border: 1px solid var(--tss-border); background: var(--tss-hover);
  color: var(--tss-fg-dim); border-radius: 6px; width: 24px; height: 24px; cursor: pointer; font-size: 14px; line-height: 1;
}
.edit-finger-head .finger-refresh-btn:hover { color: var(--tss-primary); border-color: var(--tss-primary); }
.edit-finger-truncated { font-size: 11.5px; color: var(--tss-fg-dim); }
</style>
