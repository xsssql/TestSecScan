<!-- /src/App.vue -->
<template>
  <div id="app" class="app-main-container" :style="{ fontFamily: globalFont }">

    <!-- 自绘标题栏（2026-09-24）：无边框窗口下承担标题栏 / 下拉菜单 / 最小化·最大化·关闭 -->
    <TitleBar />

    <!-- 主内容区：菜单 + 分隔条 + 功能区 -->
    <div class="content-with-menu">

      <!-- ① 左侧菜单：overflow-y 允许滚动，overflow-x 隐藏 -->
      <div
          class="menu-sidebar"
          :style="{ width: sidebarCollapsed ? '0px' : sidebarWidth + 'px' }"
          :class="{ 'sidebar-collapsed': sidebarCollapsed }"
      >
        <!-- 树形菜单滚动区（flex:1），底部固定用户中心 -->
        <div class="menu-tree-wrap">
          <TreeComponent
              :expandedNodes="expandedNodes"
              :selectedTab="selectedTab"
              :editingTasks="editingTasks"
              :viewingScanResults="viewingScanResults"
              :viewingHostAssets="viewingHostAssets"
              :viewingCaResults="viewingCaResults"
              :viewingAiHistory="viewingAiHistory"
              :viewingTaskDetails="viewingTaskDetails"
              :plugins="pluginTabs"
              :plugin-mounts="pluginMounts"
              @open-plugin-mount="openPluginMount"
              :viewingHookPack ="viewingHookPack"
              :viewingBrutes="viewingBrutes"
              @toggleNode="toggleNode"
              @selectTab="selectTab"
              @closeEditTask="closeEditTask"
              @closeScanResult="closeScanResult"
              @closeHostAssets="closeHostAssets"
              @closeBrute="closeBrute"
              @closeCaResult="closeCaResult"
              @closeAiHistory="closeAiHistory"
              @closeTaskDetail="closeTaskDetail"
              @closeHookList="closeHookList"
          />
        </div>
        <!-- 全局用户中心（POC 市场登录/注册/离线激活），侧栏底部固定 -->
        <UserCenter :collapsed="sidebarCollapsed" />
      </div>

      <!-- ② 拖动分隔条（content-with-menu 的直接子元素，不在 menu-sidebar 里） -->
      <div
          class="sidebar-resizer"
          :class="{ 'is-dragging': isSidebarDragging, 'is-collapsed': sidebarCollapsed }"
          @mousedown="startSidebarResize"
      >
        <!-- 折叠/展开箭头按钮，垂直居中显示在分隔条上 -->
        <button
            class="sidebar-collapse-btn"
            @click.stop="toggleSidebar"
            :title="sidebarCollapsed ? '展开菜单' : '收起菜单'"
        >
          <svg
              width="12" height="12" viewBox="0 0 24 24"
              fill="none" stroke="currentColor" stroke-width="2.5"
              :style="{
              transform: sidebarCollapsed ? 'rotate(180deg)' : 'rotate(0deg)',
              transition: 'transform 0.25s ease'
            }"
          >
            <polyline points="15 18 9 12 15 6"/>
          </svg>
        </button>
      </div>
<!--      <router-view />-->
      <!--  全局提示弹窗 -->
      <GlobalAlert />

      <!--  「关于」弹窗（2026-09-24）：由原生菜单「关于 → 关于 TestSecScan」经 show-about 事件打开 -->
      <AboutDialog :visible="aboutVisible" @close="aboutVisible = false" @open-guide="onAboutOpenGuide" />

      <!-- 首次使用指引（2026-10-20）：启动画面结束后自动弹一次；也可从「关于 → 使用指引」重看 -->
      <OnboardingGuide :visible="onboardingVisible" @close="closeOnboardingGuide" />

      <!-- 「发现新版本」提醒弹窗（2026-09-25）：只在**后台检查**命中时弹（手动检查不弹，结果已在面板上）。
           自动下载开启时，后台检查先**静默下载**，下载完成后才弹（2026-11-05，避免用户点「立即升级」
           后还要长时间等下载）；「立即升级」只把用户带到 tab 15 并调 panel.startUpgrade()——
           下载进度与失败原因必须画在**不会自己消失**的地方（升级会在十几秒后主动退出应用）。 -->
      <UpdatePrompt
          :visible="updatePromptVisible"
          :result="updatePromptResult"
          @close="updatePromptVisible = false"
          @install="gotoUpdateCenter('upgrade')"
      />

      <!-- ③ 右侧功能区 -->
      <div class="function-area">
        <div v-show="selectedTab === 0" class="app-content-panel">
          <!-- selectedTab：系统总览监听该值，当用户点击左侧树"系统总览"(tab 0)时重新拉取一次大屏统计数据 -->
          <Overview :selected-tab="selectedTab"/>
        </div>

        <div v-show="selectedTab === 1" class="app-content-panel">
          <ScanResult/>
        </div>
        <div v-show="selectedTab === 3" class="app-content-panel">
          <NewWebTask :editTaskData="null"  @saveTask="handleSaveNewTask"/>
        </div>
        <!-- 主机扫描（2026-10-24，tab 8300）：树节点「新建Web任务」编辑段与「指纹识别」之间 -->
        <div v-show="selectedTab === 8300" class="app-content-panel">
          <NewHostScanPanel/>
        </div>
        <!-- 指纹识别（2026-10-23，tab 8200）：树节点「新建Web任务」与「任务列表」之间。
             :active 必传（v-show 常驻挂载，切回本页时主动 reload——onMounted 时 TCP 往往未连接，
             任务历史/指纹库会一直空白，2026-10-27 修复） -->
        <div v-show="selectedTab === 8200" class="app-content-panel">
          <FingerprintPanel :active="selectedTab === 8200"/>
        </div>
        <div v-show="selectedTab === 4" class="app-content-panel">
          <TaskList @editTask="handleEditTask" @viewScanResult="handleViewScanResult" @viewScanResultTestData="handleViewScanResultTestData" @viewCaResult="handleViewCaResult" @viewHookPack="handleViewHookPack" @viewAiHistory="handleViewAiHistory" @viewHostAssets="handleViewHostAssets" @viewTaskDetail="handleViewTaskDetail" @viewMcpQueue="handleViewMcpQueue"/>
        </div>
        <!-- SCA 组件库（2026-10-25，tab 8400）：左侧树「任务列表」与「POC模板列表」之间。
             :active 必传：本面板 v-show 常驻挂载，切回本页时要主动 reload，
             让专项设置开关/后台同步的数据变化在切回瞬间可见。 -->
        <div v-show="selectedTab === 8400" class="app-content-panel">
          <ScaLibPanel :active="selectedTab === 8400"/>
        </div>
        <!-- CVE 漏洞库（2026-10-25，tab 8500）：左侧树「SCA库」与「POC模板列表」之间。
             :active 必传（v-show 常驻挂载，切回本页时主动 reload）。 -->
        <div v-show="selectedTab === 8500" class="app-content-panel">
          <CveLibPanel :active="selectedTab === 8500"/>
        </div>
        <!-- 压测报告独立页（tab 8700）已撤（2026-10-30）：报告中心并入爆破列表第⑤页签。 -->
        <div v-show="selectedTab === 5" class="app-content-panel">
          <VulnList/>
        </div>
        <div v-show="selectedTab === 6" class="app-content-panel">
          <!-- :active 必传（2026-10-20）：模块 v-show 常驻，隐藏时 CodeMirror 量不到尺寸，
               重新可见要主动 refresh，否则「发送到重放模块」后的请求框显示空白。 -->
          <ReplayModule :active="selectedTab === 6"/>
        </div>
        <!-- 爆破列表（2026-10-05 新增，tab 8100）：左侧树「专项漏洞 → 爆破列表」，
             位置在「数据包重放」下方。8100 属内置静态高位段（不占用 18+ 插件动态段，
             也不占用 1000/2000/3000/4000/7000 多实例段）。 -->
        <div v-show="selectedTab === 8100" class="app-content-panel">
          <!-- :active 必传：本模块 v-show 常驻，报文编辑器在隐藏时创建量不到尺寸，
               必须由外面告知"现在可见了"才会 refresh（否则首次打开只渲染一行、变量不高亮）。
               ref（3.538）：「发送到爆破列表」仲裁第一优先 —— 步骤①为空时静态实例直接吸收。 -->
          <BruteForceModule ref="staticBruteRef" :active="selectedTab === 8100"/>
        </div>
        <div v-show="selectedTab === 7" class="app-content-panel">
          <PathScan/>
        </div>
        <div v-show="selectedTab === 8" class="app-content-panel">
          <HookTrafficManager />
        </div>
        <div v-show="selectedTab === 9" class="app-content-panel">
          <PrivilegePluginConfig/>
        </div>
        <div v-show="selectedTab === 10" class="app-content-panel">
          <CodeAuditPanel/>
        </div>
        <div v-show="selectedTab === 11" class="app-content-panel">
          <AiAgentPanel/>
        </div>
        <div v-show="selectedTab === 12" class="app-content-panel">
          <ReversePlatformPanel/>
        </div>
        <div v-show="selectedTab === 13" class="app-content-panel">
          <EncodeDecode/>

        </div>
        <div v-show="selectedTab === 14" class="app-content-panel">
          <ScanLog/>
        </div>
        <div v-show="selectedTab === 15" class="app-content-panel">
          <UpdateCenter ref="updateCenterRef"/>
        </div>
        <div v-show="selectedTab === 16" class="app-content-panel">
          <ScanSetting @update:globalFont="setGlobalFont"/>
        </div>
        <div v-show="selectedTab === 17" class="app-content-panel">
          <PluginStorePanel/>
        </div>
        <div v-show="selectedTab === 9000" class="app-content-panel">
          <McpConfigPanel ref="mcpPanelRef"/>
        </div>

        <!-- 综合外部调用工具（2026-09-26 起为纯插件）：tab 8200 内置面板删除，
             配置页由插件包 plugin-exttools 自带（插件页签，tss.mounts.register 挂动态插件分区）。 -->
        <!-- 资产收集已插件化（2026-09-26）：内置 tab 8300 删除，功能由插件包 plugin-assets-0001
             提供（Plugin/gui build 产物，tss-plugin:// iframe 加载，入口在左侧「动态插件」分区）。 -->
<!--        <div v-show="selectedTab === 6000" class="app-content-panel">
          <Debug/>
          <TestDebug/>
          <CodeAuditPanel/>
          <highlight/>
        </div>-->

        <!-- 软件升级（2026-09-25，tab 15）：
             三条入口都归到这里 —— 左侧树「其他 → 升级」、菜单「关于 → 检查更新」、后台提醒弹窗的「立即升级」。
             用 15（与其它内置页签连号）而非 18+：18 之后是插件页（`index + 18`，数量不定），
             插在中间会随插件增减撞号。App.vue 的 gotoUpdateCenter 也固定切 15。 -->
        <!-- 动态编辑任务标签页（2026-10-24：host 类任务用主机扫描面板，web 类用 NewWebTask） -->
        <div
            v-for="(task, index) in editingTasks"
            :key="'edit-' + task.id"
            v-show="selectedTab === 1000 + index"
            class="app-content-panel"
        >
          <NewHostScanPanel
              v-if="task.ScanCategory === 'host'"
              :editTaskData="task"
              @closeEditTask="closeEditTask"/>
          <NewWebTask v-else :editTaskData="task" @saveTask="handleSaveEditTask"   @closeEditTask="closeEditTask"/>
        </div>

        <!-- 动态扫描结果标签页 -->
        <div
            v-for="(result, index) in viewingScanResults"
            :key="'scan-' + result.TaskIde"
            v-show="selectedTab === 2000 + index"
            class="app-content-panel"
        >
          <ScanResult :taskData="result" :active="selectedTab === 2000 + index"/>
        </div>

        <!-- 动态主机资产标签页（任务列表右键「查看主机资产」打开，6000+ 序号，2026-10-24） -->
        <div
            v-for="(result, index) in viewingHostAssets"
            :key="'hostasset-' + result.TaskIde"
            v-show="selectedTab === 6000 + index"
            class="app-content-panel"
        >
          <HostAssetViewer :task="result"/>
        </div>

        <!-- 动态代码审计结果标签页（任务列表右键「查看代码审计结果」打开，4000+ 序号） -->
        <div
            v-for="(result, index) in viewingCaResults"
            :key="'ca-' + result.TaskIde"
            v-show="selectedTab === 4000 + index"
            class="app-content-panel"
        >
          <CodeAuditResultPanel :taskData="result" :active="selectedTab === 4000 + index"/>
        </div>

        <!-- 动态Hook列表数据包标签页 -->
        <div
            v-for="(task, index) in viewingHookPack"
            :key="'edit-' + task.id"
            v-show="selectedTab === 3000 + index"
            class="app-content-panel"
        >
          <HookTrafficManager :hookTaskData="task"   @closeHookList="closeHookList"/>
        </div>

        <!-- 动态爆破列表页签（3.538）：「发送到爆破列表」时静态实例步骤①非空 → 新建（5000+ 段），
             左侧树同段位挂「爆破」徽章节点（TreeComponent viewingBrutes）。数据纯内存（模块 3.538
             起不落盘），重启后清空。:active 同静态实例的理由（CodeMirror 隐藏时量不到尺寸）。 -->
        <div
            v-for="(b, index) in viewingBrutes"
            :key="'brute-' + b.TaskIde"
            v-show="selectedTab === BRUTE_DYNAMIC_BASE + index"
            class="app-content-panel"
        >
          <BruteForceModule :active="selectedTab === BRUTE_DYNAMIC_BASE + index" :initial-packet="b.packet"
                            :ref="(el: any) => registerDynamicBrute(b.TaskIde, el)"/>
        </div>

        <!-- 动态 AI 渗透历史标签页（任务列表右键「查看AI渗透历史」打开，7000+ 序号）
             页签里是 AiAgentPanel 的**任务聚焦副本**：传 focusTaskIde 后历史任务列表收窄到该扫描任务，
             副本内部屏蔽了全局副作用（见 AiAgentPanel.vue 顶部说明）。 -->
        <div
            v-for="(result, index) in viewingAiHistory"
            :key="'ai-' + result.TaskIde"
            v-show="selectedTab === 7000 + index"
            class="app-content-panel"
        >
          <AiAgentPanel :focus-task-ide="result.TaskIde"/>
        </div>

        <!-- 动态任务详情标签页（任务列表右键「查看详情」打开，8000+ 序号，2026-12-16）
             页签里是该任务的完整配置（TaskIde + 全部任务/扫描参数，GetTaskDetails 同源）。 -->
        <div
            v-for="(result, index) in viewingTaskDetails"
            :key="'taskdetail-' + result.TaskIde"
            v-show="selectedTab === 8000 + index"
            class="app-content-panel"
        >
          <TaskDetailView :task="result" :active="selectedTab === 8000 + index" @close="closeTaskDetail(result.TaskIde)"/>
        </div>


        <!-- 插件标签页 -->
        <div
            v-for="(plugin, index) in plugins"
            :key="plugin.pluginId"
            v-show="selectedTab === index + 18"
            class="app-content-panel"
        >
          <!-- 2026-09-26：删除占位标题/说明（页面被挤成一句话），插件 iframe 铺满面板。
               sandbox 增加 allow-downloads（2026-09-26）：插件页生成渗透报告等产物时允许 Blob 下载 -->
          <iframe
              :src="`tss-plugin://${plugin.pluginId}/${plugin.manifest?.entry || 'index.html'}?lang=${locale}`"
              frameborder="0"
              style="width: 100%; height: 100%; border: none; display: block;"
              sandbox="allow-same-origin allow-scripts allow-downloads"
              :ref="(el: any) => attachPluginFrame(plugin.pluginId, el as HTMLIFrameElement)"
          ></iframe>
        </div>
      </div>
    </div>

    <!-- 底部状态栏：独立在 content-with-menu 外，不受拖动影响 -->
    <StatusBar/>

    <!-- 启动进度画面（2026-10-04）：进度反映三端释放/拉起真实状态，完成后揭示主界面 -->
    <BootSplash :active="bootSplashActive" @done="onBootSplashDone" />

    <!-- 首启合规同意层（2026-10-04）：必须同意《用户协议》《隐私政策》才能进入软件 -->
    <LegalConsent :visible="legalVisible" :is-update="legalIsUpdate" @agreed="onLegalAgreed" />
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, nextTick } from 'vue';
import GlobalAlert from '@/components/GlobalAlert.vue';//全局弹窗组件
import TitleBar from '@/components/TitleBar.vue';//自绘标题栏（无边框窗口）
import AboutDialog from '@/components/AboutDialog.vue';//「关于」弹窗
import OnboardingGuide from '@/components/OnboardingGuide.vue';//首次使用指引（2026-10-20）
import { hasSeenOnboarding, markOnboardingSeen } from '@/components/js/utils/onboarding';
import BootSplash from '@/components/BootSplash.vue';        // 启动进度画面（2026-10-04）
import LegalConsent from '@/components/LegalConsent.vue';    // 首启合规同意层（2026-10-04）
import { LEGAL_CONSENT_VERSION } from '@/legal/legalTexts';  // 协议版本（同意门控比对用）
import UpdateCenter from '@/components/UpdateCenter.vue';//软件升级面板
import UpdatePrompt from '@/components/UpdatePrompt.vue';//「发现新版本」提醒弹窗（2026-09-25）
import TreeComponent from '@/components/TreeComponent.vue';
import ScanResult from '@/components/ScanResult.vue';
import NewWebTask from '@/components/NewWebTask.vue';
import NewHostScanPanel from '@/components/HostScan/NewHostScanPanel.vue'; // 主机扫描面板（tab 8300，2026-10-24）
import HostAssetViewer from '@/components/HostScan/HostAssetViewer.vue';  // 主机资产明细查看器（6000+ 动态 Tab，2026-10-24）
import TaskDetailView from '@/components/subcomponent/ScanResult/TaskDetailView.vue'; // 任务详情查看器（8000+ 动态 Tab，2026-12-16）
import FingerprintPanel from '@/components/Fingerprint/FingerprintPanel.vue';
import TaskList from '@/components/TaskList.vue';
import ScaLibPanel from '@/components/subcomponent/VulnList/ScaLibPanel.vue'; // SCA 组件库独立页（tab 8400，2026-10-25 由 POC模板列表页签迁出）
import CveLibPanel from '@/components/subcomponent/VulnList/CveLibPanel.vue'; // CVE 漏洞库独立页（tab 8500，2026-10-25）
// 压测报告独立页（tab 8700）已撤（2026-10-30）：StressReportView 并入爆破列表第⑤页签（BruteStressTab）。
import { SCAN_RESULT_PAGE_SIZE } from '@/components/js/utils/scanResultPage';
import AiAgentPanel from '@/components/AiAgentPanel.vue';                  // AI 渗透代理（tab15）
import StatusBar from '@/components/StatusBar.vue';
import ScanLog from '@/components/ScanLog.vue';
import ReplayModule from '@/components/ReplayModule.vue';
import BruteForceModule from '@/components/BruteForceModule.vue';   // 爆破列表（tab 8100，2026-10-05）
import ScanSetting from '@/components/ScanSetting.vue';
import VulnList from '@/components/VulnList.vue';
import EncodeDecode from '@/components/encodingDecoding.vue';
import PathScan from '@/components/PathScan.vue';
import Overview from '@/components/Overview.vue';
import HookTrafficManager from '@/components/HookTrafficManager.vue';
import PrivilegePluginConfig from '@/components/PrivilegePluginConfig.vue';
import UserCenter from '@/components/UserCenter.vue';                        // 全局用户中心（POC 市场）
import PluginStorePanel from '@/components/PluginStorePanel.vue';
import McpConfigPanel from '@/components/McpConfigPanel.vue';               // MCP 接口服务面板（tab 9000）
import CodeAuditPanel from '@/components/CodeAuditPanel.vue';                 // 代码审计规则库（全局共享，tab 6000）
import CodeAuditResultPanel from '@/components/CodeAuditResultPanel.vue';     // 代码审计结果查看（tab 6001，方案一 2026-08-30）
import ReversePlatformPanel from '@/components/subcomponent/Dnslog/ReversePlatformPanel.vue'; // 反连平台（聚合页：DNSLog/ICMP/TCP/UDP 四个选择夹）
import tcpBus from '@/components/js/utils/tcpBus';                         
import { eventBus } from '@/components/js/utils/eventBus';// 本地事件总线（跨页签联动，如扫描结果→POC模板列表）
import { $alert } from '@/components/js/utils/alert'
import { initPluginHost, loadPlugins, attachPluginFrame, attachMessageListener, detachMessageListener, notifyPluginsLanguage, onPluginMounts, registerStaticMounts, isPluginEnabled, getLoadedPlugins } from '@/plugin/pluginHost';
import { getEnabledPlugins, unregisterPluginThemes } from '@/plugin/pluginHost';
import { toLocalizedPluginList } from '@/plugin/pluginMeta';

import { useI18n } from 'vue-i18n';
import { applyLanguage } from '@/i18n';
const { locale, t } = useI18n();

// ── 首启合规同意 + 启动画面（2026-10-04，CLAUDE.md 3.452）──────────────────
// 顺序：Vue 挂载 → 读 config.legal 判断是否需要同意 → （需要则弹同意层）→
// 启动进度画面（监听三端真实状态）→ 画面结束才发 appReady（主进程建 TCP）。
const legalVisible = ref(false);
const legalIsUpdate = ref(false);      // 协议版本升级后的重弹（顶部提示"协议已更新"）
const bootSplashActive = ref(false);
let appReadySent = false;

/** 同意后才允许建 TCP：appReady 只发一次 */
function sendAppReadyOnce(): void {
  if (appReadySent) return;
  appReadySent = true;
  window.api?.appReady();
}

/** 读本端同意记录，比对协议整体版本（任一协议实质变更 → 重新征求同意） */
async function checkLegalGate(): Promise<void> {
  try {
    // 读**标量键**而不是整个 config.legal 对象——主进程 getYaml 底层是 YAML Document
    // getIn，映射节点返回的不是普通对象，`rec.agreedVersion` 会是 undefined（实机踩坑：
    // 同意记录明明匹配却被判未同意，渲染层永远不发 appReady）
    const agreed = await window.api?.getYaml?.('config.legal.agreedVersion', '');
    if (agreed && agreed === LEGAL_CONSENT_VERSION) {
      sendAppReadyOnce();
      startBootSplash();
      // 窗口显示时机（2026-10-04 用户需求）：等启动画面真正渲染出来再显示窗口——
      // 用户看到的第一眼就是进度画面，而不是主界面的白框；主界面被不透明的启动
      // 画面完全遮住，进度走完淡出时才露出主界面
      //
      // 紧凑布局（2026-10-08 用户需求）：显示之前先让主进程把窗口缩到加载画面尺寸，
      // 否则用户第一眼看到的是"一个大窗口中间一张卡片"。顺序不能反——
      // 先缩窗口再显示，缩放过程发生在窗口可见之前（无跳动）。
      window.api?.windowBootCompact?.();
      await nextTick();
      setTimeout(() => window.api?.windowShow?.(), 60);
      return;
    }
    legalIsUpdate.value = !!(agreed && String(agreed).length > 0);
  } catch {
    // 读不到配置按"未同意"处理（首启的正常路径）
    legalIsUpdate.value = false;
  }
  // 需要同意：显示窗口（用户看到的第一个界面就是合规同意层）
  window.api?.windowShow?.();
  legalVisible.value = true;
}

/** 同意完成 → 关同意层 → 进启动画面（窗口保持隐藏，进度走完再显示） */
function onLegalAgreed(): void {
  legalVisible.value = false;
  sendAppReadyOnce();
  startBootSplash();
  // 首启路径：同意层是在**全尺寸**窗口上看的（长文要放得下），此刻才进启动画面，
  // 因此这里补一次紧凑布局——否则第一次启动的用户会看到"大窗口 + 小卡片"。
  // 用 windowShow 兜一次是为了让 60ms 后的显示与布局变更顺序稳定（窗口已可见时无副作用）。
  window.api?.windowBootCompact?.();
  nextTick(() => setTimeout(() => window.api?.windowShow?.(), 60));
}

function startBootSplash(): void {
  bootSplashActive.value = true; // BootSplash 自带 12s 兜底，纯 UI，不承载 appReady 时序
}

function onBootSplashDone(): void {
  bootSplashActive.value = false;
  // 启动进度结束 → 先还原主界面尺寸，再确保窗口可见（2026-10-04 需求：加载完再显示）。
  // 顺序很关键：还原发生在启动画面淡出（0.45s）**之前/同时**，淡出后直接露出全尺寸主界面，
  // 用户看不到"窗口先变大、内容再出现"的两段式跳变。
  window.api?.windowBootFinished?.();
  window.api?.windowShow?.();
  // 首次使用指引（2026-10-20）：等主界面淡出稳定后再弹，避免蒙层跟着启动画面一起闪。
  // 只在首次安装/首次启动自动弹一次；用户跳过或走完都由 closeOnboardingGuide 记标记。
  if (!hasSeenOnboarding()) {
    setTimeout(() => {
      if (!legalVisible.value && !onboardingVisible.value) onboardingVisible.value = true;
    }, 700);
  }
}
// 插件代码式挂载（2026-09-26）：插件页面调用 tss.mounts.register 声明入口（如动态插件分区），
// App.vue 消费注册表并映射点击行为：panel:<name> = 内置配置面板页签；plugin:<id> = 插件自身页签
//
// 去重（2026-09-28 用户反馈"动态插件下面好多重复显示"）：注册了挂载入口的插件，本身已经有一个
// 插件页签（下方 plugins → tab 18+N），两条都渲染在左侧「动态插件」分区里就是同一个插件的两个
// 入口（标题还可能一中一英）。这里按 pluginId 把"已有页签"的挂载项滤掉——入口身份是
// (pluginId, mountPoint)，页签才是可点击打开页面的那个，挂载项只在"没有页签"时才有存在意义。
const rawPluginMounts = ref<Array<{ pluginId: string; mountPoint: string; title: string; open: string }>>([]);
const pluginMounts = computed(() =>
  rawPluginMounts.value.filter(
    (m) => m.mountPoint === 'dynamic_plugins' && !plugins.value.some((p: any) => p.pluginId === m.pluginId)
  )
);
function openPluginMount(m: { open: string; pluginId: string }): void {
  const openPluginTab = (id: string): boolean => {
    const idx = plugins.value.findIndex((p: any) => p.pluginId === id);
    if (idx >= 0) {
      selectTab(idx + 18);
      return true;
    }
    return false;
  };
  if (m.open.startsWith('panel:')) {
    // 2026-09-26：sqlmap 检测与外部工具均已插件化（插件页自带表单，open='plugin:<uuid>'
    // 打开插件页签），内置面板 tab 8100/8200 删除，panel: 前缀保留兜底（当前无映射项）。
    const panels: Record<string, number> = {};
    const tab = panels[m.open.slice(6)];
    if (tab) selectTab(tab);
    return;
  }
  const target = m.open.startsWith('plugin:') ? m.open.slice(7) : m.pluginId;
  if (!openPluginTab(target)) {
    // 插件未安装到 GUI（GuiConfig/plugins 下没有副本）：挂载入口只声明不生效
    $alert.info(t('common.tip'), t('PluginStore.Hint.PluginNotInstalled'));
  }
}
onPluginMounts((list) => { rawPluginMounts.value = list; });

// ── 静态挂载声明（2026-09-26 恢复 3.323 静态路，补齐 3.324 缺失的实现）──────────
// 从控制器本地插件列表（info.yaml mountPoints）构建「动态插件」分区入口：未安装也显示，
// 点击未安装插件时提示引导安装；插件页运行后的代码注册（tss.mounts.register）覆盖静态项。
function loadStaticMounts(): void {
  const result = { CommandA: 'GetPluginLocalList', Data: {} }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

// ── 插件对账（2026-09-27 起，2026-09-28 改为**目录指纹**口径）────────────────────────
// 上报的不是「已加载插件清单」而是插件目录一级子目录的内容指纹表 { uuid: hash }：
//   ① 与加载结果解耦——插件页白屏/manifest 校验失败时该插件仍在指纹表里，控制器不会
//      把它当"GUI 没有"反复重推，也能对账出"副本陈旧"；② 目录里的多余副本（历史遗留、
//      控制器已删）才能被 diff 出来。
// 算法与控制器/节点侧 pluginDirHash 逐字镜像，见 electron/eleMain/plugin/pluginFingerprint.ts。
// 控制器回包 deleted=删除墓碑（GUI 离线错过的删除）/unknown=控制器已无包的幽灵/stale=内容
// 不一致的陈旧副本，由主进程 plugin:reconcile-ghosts 清本地。
// ⚠️ 必须在 loadPlugins() **之后**调用：虽然指纹本身不依赖加载，但清完本地副本要立即刷新
// 界面（页签/挂载入口），否则用户看到的是"已经删了但列表还在"的过渡态。
async function syncGuiPartsReconcile(): Promise<void> {
  let hashes: Record<string, string> = {}
  try {
    hashes = (await window.api?.pluginFingerprints?.()) || {}
  } catch (e) {
    console.warn('[App] 插件目录指纹采集失败，回退为空表:', e)
  }
  const result = { CommandA: 'SyncPluginGuiParts', Data: { guiHashes: hashes } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
function onGuiPartsSynced(data: any): void {
  try {
    const raw = typeof data === 'string' ? data : new TextDecoder('utf-8').decode(new Uint8Array(data as ArrayBuffer))
    const msg = JSON.parse(raw)
    const d = msg?.Data || msg || {}
    const deleted: string[] = Array.isArray(d.deleted) ? d.deleted : []
    const unknown: string[] = Array.isArray(d.unknown) ? d.unknown : []
    const stale: string[] = Array.isArray(d.stale) ? d.stale : []
    const sent = Number(d.sent) || 0
    // 清理清单 = 幽灵 ∪ 陈旧 ∪ 墓碑（控制器删过、本 GUI 离线错过通知的）
    const cleanup = Array.from(new Set([...unknown, ...stale, ...deleted]))
    if (!cleanup.length) {
      if (sent > 0) console.log('[App] 插件对账：控制器补发', sent, '个插件（内容缺失或指纹不一致）')
      return
    }
    window.api?.pluginReconcileGhosts?.(cleanup, [])?.then?.((r: any) => {
      if (r && (r.removed?.length || r.cacheOnly?.length)) {
        console.log('[App] 插件对账清理完成：运行副本已删', r.removed, '；dev 模式移入回收站', r.cacheOnly)
        // 清完立即刷新插件页签与「动态插件」挂载入口，避免"已删但仍显示"
        refreshPluginTabs()
        loadStaticMounts()
        window.dispatchEvent(new CustomEvent('tss-plugins-loaded'))
      }
    })
  } catch (e) {
    console.warn('[App] 插件对账回包解析失败:', e)
  }
}
function onLocalList(data: any): void {
  try {
    const raw = typeof data === 'string' ? data : new TextDecoder('utf-8').decode(new Uint8Array(data as ArrayBuffer))
    const msg = JSON.parse(raw)
    const d = msg?.Data || msg || {}
    const items: any[] = Array.isArray(d.items) ? d.items : []
    const loc = locale.value === 'en' ? 'en' : 'cn'
    const mounts = items
        .filter((it) => Array.isArray(it?.mountPoints?.gui) && it.mountPoints.gui.includes('dynamic_plugins'))
        .filter((it) => isPluginEnabled(String(it.uuid))) // 停用的插件不显示挂载入口（2026-09-26）
        // 未安装到 GUI 的插件不显示入口（2026-09-27 用户要求：此前"未安装也显示"引导安装，
        // 点击只会得到"尚未安装"提示，反而像幽灵插件）；安装完成后 onPluginInstalled 会重拉本列表
        .filter((it) => getLoadedPlugins().some((p) => p.pluginId === String(it.uuid)))
        .map((it) => {
          let title: string = it.name || it.uuid
          try {
            const pick = it.languages?.[loc] || it.languages?.cn || ''
            if (pick) {
              const l = JSON.parse(pick)
              title = l.name || title
            }
          } catch { /* languages 是字符串化的 JSON，解析失败退回 name */ }
          return { pluginId: String(it.uuid), mountPoint: 'dynamic_plugins', title }
        })
    registerStaticMounts(mounts)
  } catch (e) {
    console.warn('[App] 静态挂载声明解析失败:', e)
  }
}

// 全局字体引用
const globalFont = ref<string>("Segoe UI, Arial, sans-serif, 仿宋, 宋体, 楷体");

// 「关于」弹窗开关（2026-09-24）：由主进程原生菜单的 show-about 事件置位（见 onMounted）
const aboutVisible = ref<boolean>(false);

// 首次使用指引（2026-10-20）：自动弹一次 + 「关于」里可重看
const onboardingVisible = ref<boolean>(false);

function onAboutOpenGuide(): void {
  aboutVisible.value = false;
  onboardingVisible.value = true;
}

function closeOnboardingGuide(): void {
  onboardingVisible.value = false;
  // 走完或任意一步跳过都算已看过，之后不再自动弹（仍可从「关于」手动打开）
  markOnboardingSeen();
}

// ── 软件升级（2026-09-25）──────────────────────────────────────────────
// 提醒弹窗只在**后台**检查命中新版本时弹（手动检查的结果已画在面板上，见 onMounted 里的说明）
const updatePromptVisible = ref<boolean>(false);
const updatePromptResult = ref<any>(null);
/** 升级面板引用：弹窗的「立即升级」把用户带到面板，并由面板执行下载+应用 */
const updateCenterRef = ref<any>(null);
/** 升级事件取消订阅（onUnmounted 清理，避免热重载叠加监听） */
let updateEventOff: (() => void) | null = null;

// 动态任务/结果列表/Hook数据包
const editingTasks = ref<any[]>([]);       // 存储正在编辑的任务对象数组
const viewingScanResults = ref<any[]>([]); // 存储正在查看结果的任务对象数组
const viewingHostAssets = ref<any[]>([]);  // 存储正在查看主机资产的任务对象数组（6000+ 动态页签，2026-10-24）
const viewingCaResults = ref<any[]>([]);   // 存储正在查看代码审计结果的任务对象数组（任务列表右键打开）
const viewingAiHistory = ref<any[]>([]);   // 存储正在查看 AI 渗透历史的任务对象数组（7000+ 聚焦页签，2026-09-23）
const viewingTaskDetails = ref<any[]>([]); // 存储正在查看任务详情的任务对象数组（8000+ 动态页签，2026-12-16）
const viewingHookPack = ref<any[]>([]); // 存储正在查看Hook数据包的任务对象数组

// ───────────────────────── 动态爆破列表页签（3.538） ─────────────────────────
// 「发送到爆破列表」时静态爆破（tab 8100）步骤①已有内容 → 新建一个动态实例（5000+ 段），
// 左侧树同段位挂「爆破」徽章节点，效果与「查看扫描结果」的 2000+ 段一致。
// 数据纯内存（BruteForceModule 3.538 起不落盘），重启后随页面清空。
const viewingBrutes = ref<any[]>([]);
const BRUTE_DYNAMIC_BASE = 5000;           // 动态爆破段基址（1000/2000/3000/4000/7000 已占用）
let bruteSeq = 0;                          // 实例命名序号（语言无关，仅展示用）
let lastBruteTab = 8100;                   // 最近一次「发送到爆破列表」的落点（ai-goto-brute 切页签用）
const staticBruteRef = ref<any>(null);     // 静态爆破实例（tab 8100，仲裁第一优先）
const dynamicBruteRefs = new Map<string, any>(); // TaskIde → 动态实例（仲裁第二优先：吸收空步骤①的实例）


// 基础状态
const expandedNodes = ref<Record<string, boolean>>({ root: true });
const selectedTab   = ref<number>(0);
const serverResponse = ref<string>('');
const plugins       = ref<any[]>([]);
/**
 * 插件页签的**按当前界面语言命名**列表（2026-09-27 修）。
 *
 * 之前左侧「动态插件」页签直接渲染 manifest.name —— 那是安装时写死的中文名，
 * 于是软件语言切成英文后：插件页自己注册的入口显示英文名、页签仍是中文名，
 * 同一个插件看起来像两个（用户报的 bug）。名称的多语言表由安装器随 manifest 一起落盘
 * （names 字段），这里按 locale 取；顺序与 plugins 完全一致（页签号 = 下标 + 18）。
 */
const pluginTabs = computed(() =>
  toLocalizedPluginList(plugins.value, locale.value)
);

// ==================== 侧边栏拖动和折叠 ====================
const sidebarWidth      = ref<number>(320)   // 当前侧边栏宽度（px）
const sidebarCollapsed  = ref<boolean>(false) // 是否已折叠
const isSidebarDragging = ref<boolean>(false) // 是否正在拖动
const MIN_SIDEBAR_WIDTH = 160        // 拖动最小宽度
const MAX_SIDEBAR_WIDTH = 520        // 拖动最大宽度
let   sidebarDragStartX: number = 0
let   sidebarDragStartW: number = 0

// 折叠/展开切换
function toggleSidebar(): void {
  sidebarCollapsed.value = !sidebarCollapsed.value;
}

// 开始拖动分隔条
function startSidebarResize(event: MouseEvent): void {
  // 如果点的是折叠按钮则不触发拖动
  if ((event.target as HTMLElement).closest('.sidebar-collapse-btn')) return;

  isSidebarDragging.value = true;
  sidebarDragStartX = event.clientX;
  sidebarDragStartW = sidebarCollapsed.value ? 0 : sidebarWidth.value;

  document.addEventListener('mousemove', onSidebarResize);
  document.addEventListener('mouseup',   onSidebarResizeEnd);
  document.body.style.userSelect = 'none';
  document.body.style.cursor     = 'col-resize';
}

function onSidebarResize(event: MouseEvent): void {
  if (!isSidebarDragging.value) return;
  const delta: number    = event.clientX - sidebarDragStartX;
  const newWidth: number = sidebarDragStartW + delta;

  // 拖到很窄时自动折叠
  if (newWidth < MIN_SIDEBAR_WIDTH - 40) {
    sidebarCollapsed.value = true;
    return;
  }

  // 从折叠态向右拖时自动展开
  if (sidebarCollapsed.value && newWidth >= MIN_SIDEBAR_WIDTH - 40) {
    sidebarCollapsed.value = false;
  }

  sidebarWidth.value = Math.min(MAX_SIDEBAR_WIDTH, Math.max(MIN_SIDEBAR_WIDTH, newWidth));
}

function onSidebarResizeEnd(): void {
  isSidebarDragging.value = false;
  document.removeEventListener('mousemove', onSidebarResize);
  document.removeEventListener('mouseup',   onSidebarResizeEnd);
  document.body.style.userSelect = '';
  document.body.style.cursor     = '';
}



function toggleNode(node: string): void {
  expandedNodes.value[node] = !expandedNodes.value[node];
}

function selectTab(index: number): void {
  selectedTab.value = index;
}

// 「压力测试」独立树入口已撤（2026-10-30，用户需求）：压测完全并入爆破列表（tab 8100）——
// 配置在①②③页签、启动走①「立即执行」下方的压测模式开关、任务列表与报告在第⑤页签。
// selectStressTab 与 tab 8700（压测报告独立页）随之移除。

/**
 * 打开「软件升级」面板（tab 15，与 App.vue 里的 v-show 面板、TreeComponent 入口同号）。
 *
 * 三条入口共用（2026-09-25）：
 *   - 左侧树「其他 → 升级」    → 'none'（只切页签）
 *   - 菜单「关于 → 检查更新」  → 'check'（切过去并立即检查一次）
 *   - 提醒弹窗「立即升级」      → 'upgrade'（切过去并直接开始下载+应用）
 *
 * 为什么用 nextTick：面板用 v-show 常驻挂载，ref 在挂载后即有效；
 * 但入口可能在挂载完成前被触发（如启动即命中的后台检查），下一帧再取 ref 更稳。
 *
 * 2026-11-05 修复：此前这里写的是 8000，而 8000 的面板早已并入 tab 15（8000 那段被注释掉），
 * 于是菜单「关于 → 检查更新」切到一个不存在的页签 —— 右侧整块白屏（实测报障）。
 * 页签号只保留**一个**事实来源：更新面板自己的 v-show 值。
 */
async function gotoUpdateCenter(action: 'none' | 'check' | 'upgrade' = 'none'): Promise<void> {
  selectTab(15);
  await nextTick();
  const panel: any = updateCenterRef.value;
  if (!panel) return;
  if (action === 'check') await panel.checkNow?.();
  if (action === 'upgrade') await panel.startUpgrade?.();
}

function handleViewHookPack(taskData: any): void {
  console.log('[App.vue] 收到Hook数据包查看:', taskData);
// 【修复】：对齐 ID 字段，TaskList 发送的是 TaskIde
  const targetId = taskData.TaskIde;
  if (!targetId) {
    console.error('任务 ID (TaskIde) 缺失，无法查看Hook数据包');
    return;
  }

  // 【修复】：在 editingTasks 数组中检查 targetId 是否已存在
  // 这里我们比较的是 r.TaskIde，因为我们在下方 push 的时候明确保存了这个字段
  const existingIndex: number = viewingHookPack.value.findIndex((t: any) => t.TaskIde === targetId);


  if (existingIndex !== -1) {
    // 如果任务已存在，直接切换到对应的动态 Tab (1000 + 索引)
    console.log(`任务 ${targetId} 已在Hook数据包列表中，切换 Tab`);
    selectedTab.value = 3000 + existingIndex;
  } else {
    // 如果任务不存在，追加到编辑列表
    console.log(`任务 ${targetId} 到Hook数据包`);

    // 【修复】：构建符合要求的对象结构，显式映射关键字段
    viewingHookPack.value.push({
      TaskIde: targetId,         // 保存统一的 ID，供 findIndex 使用
      TaskName: taskData.TaskName, // 保存统一的名称
      // 这里可以顺便兼容一下 TreeComponent 之前可能期待的小写（可选，主要看 NewWebTask 期待什么）
      taskName: taskData.TaskName,
      targetIp: taskData.ScanDomain, // 映射域名/IP
      ...taskData // 保留原始所有数据，供表单回显
    });

    // 切换到新添加的任务 Tab (即数组的最后一项)
    selectedTab.value = 3000 + (viewingHookPack.value.length - 1);
  }
}

function handleEditTask(taskData: any): void {
  console.log('[App.vue] 收到编辑任务请求:', taskData);

  // 【修复】：对齐 ID 字段，TaskList 发送的是 TaskIde
  const targetId = taskData.TaskIde;
  if (!targetId) {
    console.error('任务 ID (TaskIde) 缺失，无法编辑');
    return;
  }

  // 【修复】：在 editingTasks 数组中检查 targetId 是否已存在
  // 这里我们比较的是 r.TaskIde，因为我们在下方 push 的时候明确保存了这个字段
  const existingIndex: number = editingTasks.value.findIndex((t: any) => t.TaskIde === targetId);

  if (existingIndex !== -1) {
    // 如果任务已存在，直接切换到对应的动态 Tab (1000 + 索引)
    console.log(`任务 ${targetId} 已在编辑列表中，切换 Tab`);
    selectedTab.value = 1000 + existingIndex;
  } else {
    // 如果任务不存在，追加到编辑列表
    console.log(`添加任务 ${targetId} 到编辑列表`);

    // 【修复】：构建符合要求的对象结构，显式映射关键字段
    editingTasks.value.push({
      TaskIde: targetId,         // 保存统一的 ID，供 findIndex 使用
      TaskName: taskData.TaskName, // 保存统一的名称
      // 这里可以顺便兼容一下 TreeComponent 之前可能期待的小写（可选，主要看 NewWebTask 期待什么）
      taskName: taskData.TaskName,
      targetIp: taskData.ScanDomain, // 映射域名/IP
      ...taskData // 保留原始所有数据，供表单回显
    });

    // 切换到新添加的任务 Tab (即数组的最后一项)
    selectedTab.value = 1000 + (editingTasks.value.length - 1);
  }
}

//查看扫描结果
function handleViewScanResult(taskData: any): void {
  console.log('[App.vue] 收到查看扫描结果请求:', taskData);

  // TaskList 派发的是 TaskIde
  const targetId = taskData.TaskIde;
  if (!targetId) {
    console.error('任务 ID (TaskIde) 缺失，无法查看结果');
    return;
  }

  // 在 viewingScanResults 数组中通过 TaskIde 检查任务是否已打开
  const existingIndex: number = viewingScanResults.value.findIndex((r: any) => r.TaskIde === targetId);

  if (existingIndex !== -1) {
    // 如果任务结果已在查看中，直接切换 Tab (2000 + 索引)
    console.log(`任务结果 ${targetId} 已打开，切换 Tab`);
    selectedTab.value = 2000 + existingIndex;
  } else {
    // 如果任务未打开，追加到查看列表，从而在树形框和功能区同时显示
    console.log(`打开新的任务结果 Tab: ${targetId}`);

    // 【修复核心】：在此处构建完美的结构供子组件使用
    viewingScanResults.value.push({
      TaskIde: targetId,           // 用于父组件 findIndex 判断
      taskName: taskData.TaskName, // 【修复】：明确将大写的 TaskName 赋值给子组件 TreeComponent 期待的小写 taskName 属性
      targetIp: taskData.ScanDomain,
      ...taskData                  // 保留 Go 端返回的 Critical, High 等漏洞统计全量数据，供 ScanResult 面板使用
    });

    // 切换到新打开的任务结果 Tab (即数组的最后一项)
    selectedTab.value = 2000 + (viewingScanResults.value.length - 1);

    // 打开结果 Tab 后，向控制器请求该任务的全部漏洞数组（整批下发，供 ScanResult.vue 显示）
    requestTaskScanResult(targetId);
  }
}

/**
 * 请求控制器获取指定任务的扫描结果。
 *
 * 控制器收到后会将 conf.TaskScanResult 通过 TCP 返回给 GUI，
 * ScanResult.vue 通过 tcpBus 订阅 'GetTaskScanResult' 通道接收并构建树形。
 * 注意：数据必须按 {CommandA, Data} 包裹，控制器才会正确解析到 JsonCommandAndData.Data。
 *
 * 2026-09-19：**补上 Offset/Limit**（首屏按页拉取）。此前这里只发 `{TaskIde, TestData}`，
 * 而 `ScanResult.vue` 的刷新/「加载更多」早已按分页协议发 `Offset/Limit` —— 两条请求路径
 * 用了**两套口径**：控制器 `search.Limit > 0` 才走分页分支，否则回退"整批下发"。
 * 结果是首屏把整份漏洞数组一次性拉回来（正是分页要避免的），且与刷新路径行为不一致。
 * 这里与 ScanResult.vue 对齐，统一走分页。
 *
 * @param taskIde 任务唯一标识符
 * @param testData 是否请求测试数据（true=控制器返回模拟漏洞数据，用于观察界面效果）
 */
function requestTaskScanResult(taskIde: string, testData: boolean = false): void {
  if (!taskIde) return;
  try {
    const payload = JSON.stringify({
      CommandA: 'GetTaskScanResult',
      // Lite（2026-10-23）：列表轻量模式，控制器不回传 Flows（完整抓包）。GUI 树/详情只读 Requests，
      // Flows 无消费点且体积大——去掉后大任务刷新时的序列化/TCP/JSON.parse 开销显著下降。
      Data: { TaskIde: taskIde, TestData: testData, Offset: 0, Limit: SCAN_RESULT_PAGE_SIZE, Lite: true }
    });
    window.api?.TcpSend('MainGui', 'GetTaskScanResult', '', '', payload)
      .catch((err: any) => console.error(`[App.vue] 请求任务[${taskIde}]扫描结果失败:`, err));
  } catch (err) {
    console.error(`[App.vue] 请求任务[${taskIde}]扫描结果异常:`, err);
  }
}

/**
 * 查看扫描结果测试数据：打开（或复用）结果 Tab，并让控制器返回模拟的漏洞数据
 * 便于开发阶段观察"查看扫描结果"界面是否满足要求。
 * @param taskData 右键选中的任务对象
 */
// gotoTaskResultHandler 跨任务历史跳转事件处理器（HistoryModal 点击任务名触发，2026-11-07）
const gotoTaskResultHandler = (e: Event): void => {
  const d = (e as CustomEvent)?.detail;
  if (d?.TaskIde) handleViewScanResult(d);
};

function handleViewScanResultTestData(taskData: any): void {
  console.log('[App.vue] 收到查看扫描结果测试数据请求:', taskData);
  const targetId = taskData.TaskIde;
  if (!targetId) {
    console.error('任务 ID (TaskIde) 缺失，无法查看测试数据');
    return;
  }

  const existingIndex: number = viewingScanResults.value.findIndex((r: any) => r.TaskIde === targetId);
  if (existingIndex !== -1) {
    // 结果 Tab 已打开：标记为测试数据模式并重新请求测试数据
    viewingScanResults.value[existingIndex].testData = true;
    selectedTab.value = 2000 + existingIndex;
    requestTaskScanResult(targetId, true);
  } else {
    // 未打开：新增结果 Tab（带 testData 标记，ScanResult.vue 挂载后自动加载测试数据）
    viewingScanResults.value.push({
      TaskIde: targetId,
      taskName: taskData.TaskName,
      targetIp: taskData.ScanDomain,
      testData: true,
      ...taskData
    });
    selectedTab.value = 2000 + (viewingScanResults.value.length - 1);
  }
}

//查看代码审计结果：多实例动态 tab（4000+ 序号），同一任务重复点击只切换不重复打开
function handleViewCaResult(taskData: any): void {
  const targetId = taskData?.TaskIde;
  if (!targetId) {
    console.error('任务 ID (TaskIde) 缺失，无法查看代码审计结果');
    return;
  }
  const existingIndex: number = viewingCaResults.value.findIndex((r: any) => r.TaskIde === targetId);
  if (existingIndex !== -1) {
    // 已打开：直接切换到对应 Tab
    selectedTab.value = 4000 + existingIndex;
    return;
  }
  viewingCaResults.value.push({
    TaskIde: targetId,
    taskName: taskData.TaskName,
    ...taskData
  });
  selectedTab.value = 4000 + (viewingCaResults.value.length - 1);
}

//关闭代码审计结果
function closeCaResult(resultId: any): void {
  const index: number = viewingCaResults.value.findIndex((r: any) => r.TaskIde === resultId);
  if (index !== -1) {
    if (selectedTab.value === 4000 + index) {
      selectedTab.value = 4; // 切回任务列表（代码审计结果的入口）
    } else if (selectedTab.value > 4000 + index && selectedTab.value < 5000) {
      selectedTab.value -= 1; // 修正后续审计 Tab 索引
    }
    viewingCaResults.value.splice(index, 1);
  }
}

//查看 AI 渗透历史（2026-09-23）：多实例动态 tab（7000+ 序号），页签里是 AiAgentPanel 的任务聚焦副本。
// 此前该入口弹 AiHistoryModal 模态框（只读历史，不能继续对话/看流），改成页签后与 4000+ 代码审计结果一致：
// 同一任务重复点击只切换不重复打开，且左侧树上有 [AI] 胶囊节点可辨识。
function handleViewAiHistory(taskData: any): void {
  const targetId = taskData?.TaskIde;
  if (!targetId) {
    console.error('任务 ID (TaskIde) 缺失，无法查看 AI 渗透历史');
    return;
  }
  const existingIndex: number = viewingAiHistory.value.findIndex((r: any) => r.TaskIde === targetId);
  if (existingIndex !== -1) {
    selectedTab.value = 7000 + existingIndex;
    return;
  }
  viewingAiHistory.value.push({
    TaskIde: targetId,
    taskName: taskData.TaskName,
    ...taskData
  });
  selectedTab.value = 7000 + (viewingAiHistory.value.length - 1);
}

// 查看 MCP 认领队列（2026-12-28 深链接）：任务列表右键 → 切到 MCP 接口面板（tab 9000）的
// 「认领队列」页签并按该 TaskIde 筛选。面板 v-show 常驻挂载，nextTick 后 ref 必有效。
const mcpPanelRef = ref<any>(null)
async function handleViewMcpQueue(taskData: any): Promise<void> {
  const targetId = String(taskData?.TaskIde || '')
  selectTab(9000)
  await nextTick()
  try { await mcpPanelRef.value?.openQueueForTask?.(targetId) } catch (e) { console.error('[App.vue] 打开认领队列失败:', e) }
}

//关闭 AI 渗透历史页签
function closeAiHistory(resultId: any): void {
  const index: number = viewingAiHistory.value.findIndex((r: any) => r.TaskIde === resultId);
  if (index !== -1) {
    if (selectedTab.value === 7000 + index) {
      selectedTab.value = 4; // 切回任务列表（AI 渗透历史的入口）
    } else if (selectedTab.value > 7000 + index && selectedTab.value < 8000) {
      selectedTab.value -= 1; // 修正后续 AI 页签索引（上界保护）
    }
    viewingAiHistory.value.splice(index, 1);
  }
}

//关闭编辑任务
function closeEditTask(taskId: any): void {
  // 【修复】：使用 TaskIde 进行 findIndex
  const index: number = editingTasks.value.findIndex((t: any) => t.TaskIde === taskId);

  if (index !== -1) {
    // 完美的页签兜底算法保持不变
    if (selectedTab.value === 1000 + index) {
      // 2026-10-14 修复：原来切到 tab 2（早已不存在的"新建任务"页签，面板清单里没有 2）
      // ⇒ 关掉正在编辑的任务后右侧整片空白（用户报障）。兜底应回到**任务列表**（tab 4），
      // 与「关闭扫描结果→回扫描结果列表」(tab 1) 同一口径。见 CLAUDE.md 3.626。
      selectedTab.value = 4; // 切回"任务列表"
    } else if (selectedTab.value > 1000 + index && selectedTab.value < 2000) {
      selectedTab.value -= 1; // 修正后续 Tab 的索引
    }
    // 从列表中移除
    editingTasks.value.splice(index, 1);
  }
}

//关闭扫描结果
function closeScanResult(resultId: any): void {
  // 【修复】：使用 TaskIde 进行 findIndex
  const index: number = viewingScanResults.value.findIndex((r: any) => r.TaskIde === resultId);

  if (index !== -1) {
    if (selectedTab.value === 2000 + index) {
      selectedTab.value = 1; // 切回静态的“扫描结果(汇总是概览吗？)”
    } else if (selectedTab.value > 2000 + index && selectedTab.value < 3000) {
      selectedTab.value -= 1; // 修正后续 Tab 索引（上界保护：不误减 3000+/4000+ 页签）
    }
    viewingScanResults.value.splice(index, 1);
  }
}

//查看主机资产（2026-10-24）：任务列表右键「查看主机资产」→ 6000+ 动态页签（多实例，按 TaskIde 去重）
function handleViewHostAssets(taskData: any): void {
  const targetId = taskData?.TaskIde;
  if (!targetId) return;

  const existingIndex: number = viewingHostAssets.value.findIndex((r: any) => r.TaskIde === targetId);
  if (existingIndex !== -1) {
    selectedTab.value = 6000 + existingIndex;
    return;
  }
  viewingHostAssets.value.push({
    TaskIde: targetId,
    taskName: taskData.TaskName || targetId,
    ...taskData,
  });
  selectedTab.value = 6000 + (viewingHostAssets.value.length - 1);
}

//关闭主机资产页签
function closeHostAssets(resultId: any): void {
  const index: number = viewingHostAssets.value.findIndex((r: any) => r.TaskIde === resultId);
  if (index !== -1) {
    if (selectedTab.value === 6000 + index) {
      selectedTab.value = 4; // 切回任务列表
    } else if (selectedTab.value > 6000 + index && selectedTab.value < 7000) {
      selectedTab.value -= 1; // 上界保护：不误减 7000+ 页签
    }
    viewingHostAssets.value.splice(index, 1);
  }
}

// 查看详情（2026-12-16）：任务列表右键「查看详情」→ 8000+ 动态页签（多实例，按 TaskIde 去重）
function handleViewTaskDetail(taskData: any): void {
  const targetId = taskData?.TaskIde;
  if (!targetId) return;
  const existingIndex: number = viewingTaskDetails.value.findIndex((r: any) => r.TaskIde === targetId);
  if (existingIndex !== -1) {
    selectedTab.value = 8000 + existingIndex;
    return;
  }
  viewingTaskDetails.value.push({
    TaskIde: targetId,
    taskName: taskData.TaskName || targetId,
    ...taskData,
  });
  selectedTab.value = 8000 + (viewingTaskDetails.value.length - 1);
}

//关闭任务详情页签
function closeTaskDetail(resultId: any): void {
  const index: number = viewingTaskDetails.value.findIndex((r: any) => r.TaskIde === resultId);
  if (index !== -1) {
    if (selectedTab.value === 8000 + index) {
      selectedTab.value = 4; // 切回任务列表
    } else if (selectedTab.value > 8000 + index && selectedTab.value < 8100) {
      selectedTab.value -= 1; // 上界保护：不误减 8100+ 静态页签
    }
    viewingTaskDetails.value.splice(index, 1);
  }
}

//关闭全局Hook列表
function closeHookList(resultId: any): void {
  // 【修复】：使用 TaskIde 进行 findIndex
  const index: number = viewingHookPack.value.findIndex((r: any) => r.TaskIde === resultId);

  if (index !== -1) {
    if (selectedTab.value === 3000 + index) {
      selectedTab.value = 1; // 切回静态的“扫描结果(汇总是概览吗？)”
    } else if (selectedTab.value > 3000 + index && selectedTab.value < 4000) {
      selectedTab.value -= 1; // 修正后续 Tab 索引（上界保护：不误减 4000+ 页签）
    }
    viewingHookPack.value.splice(index, 1);
  }
}

function handleSaveNewTask(taskData: any): void  { console.log('保存新建任务:', taskData); }
function handleSaveEditTask(taskData: any): void { closeEditTask(taskData.TaskIde); }
function setGlobalFont(font: string): void          { globalFont.value = font; }

// 语言切换（2026-09-17 重写）：走 i18n 运行时的 applyLanguage ——
// 除了切 locale，还会从 GuiConfig/language/<code>.json 热加载（译者改文件即生效，无需重新构建）。
async function changeLanguageCC(lang: string): Promise<void> {
  const code = await applyLanguage(lang);
  locale.value = code;
  // 插件多语言（2026-09-25）：界面语言切换时同步广播给全部插件 iframe（约定见 pluginHost.ts）
  notifyPluginsLanguage(code);
  // 静态挂载声明（2026-09-26）：标题取 info.yaml 当前语言名，切语言后重拉刷新
  loadStaticMounts();
}

// ============================================================
// ===== TCP 统一监听入口
// ============================================================
function initTcpListeners(): void {
  window.api?.onReceiveGoData((commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: any, data: any) => {
    // 2026-09-06：常用功能回包到达诊断日志（排查「请耐心等待」用；DevTools 控制台可见）
    // 静态挂载声明：控制器本地插件列表回包 → 构建「动态插件」分区入口。
    // 注意不要 return：继续 tcpBus.broadcast，插件商店「我的插件」页订阅同一回包。
    if (commStr2 === 'GetPluginLocalListResult') {
      onLocalList(data)
    }
    // 插件对账回包（2026-09-28 起为**目录指纹**差集）：SyncPluginGuiPartsResult 带
    // deleted（删除墓碑）/ unknown（控制器已无包的幽灵）/ stale（同名但内容不一致的陈旧副本），
    // 交给主进程清本地（plugin:reconcile-ghosts）
    if (commStr2 === 'SyncPluginGuiPartsResult') {
      onGuiPartsSynced(data)
    }
    if (commStr2 === 'excCommand') {
      console.log(`[TCP诊断] 收到 excCommand 回包: cmd1=${commStr1} cmd3=${commStr3} cmd4=${commStr4}`);
      // 双通道兜底：结果由全局入口直接转发给设置页（组件级 tcpBus 订阅失效时仍能显示，
      // 2026-09-06 实测：回包已到渲染层但 ScanSetting 结果区不更新）
      try {
        const strData = new TextDecoder('utf-8').decode(new Uint8Array(data as ArrayBuffer));
        const j = JSON.parse(strData);
        if (j && j.CommandA === 'excCommand') {
          window.dispatchEvent(new CustomEvent('exc-command-result', { detail: j.Data }));
          console.log('[TCP诊断] excCommand 结果已转发给设置页(window 事件)');
        }
      } catch (e) {
        console.error('[TCP诊断] excCommand 结果转发失败:', e);
      }
    }
    tcpBus.broadcast(commStr1, commStr2, commStr3, commStr4, source, data);
  });


  window.api?.MsgTips((arg1: any, arg2: any, level: any) => {
    tcpBus.emitMsgTips(arg1, arg2, level);
  });

  // 3. 【新增】监听 TCP 状态改变
  // 这里的 'TcpStatusChange' 对应你在 main.js 和 preload.js 中定义的频道名
  window.api?.onTcpStatusChange((status: { connected: boolean }) => {
    tcpBus.emitStatusChange(status);

    // 可选：如果断开了，自动清空业务数据的历史缓存，防止重连后回放旧数据
    if (!status.connected) {
      tcpBus.clearHistory();
    }
  });

  // 监听主进程消息,提示消息弹窗
  window.api?.onGlobalAlert((payload:any) => {
    $alert.info(
        payload.title,
        payload.message,
        payload.duration
    )
  })

  // 监听主进程消息,清空消息提示框
  window.api?.onGlobalAlertClear(() => {
    $alert.clear()
  })

  // 渲染层接收通道就绪广播（2026-10-14，见 CLAUDE.md 3.624）：
  // 常驻挂载的页签组件（VulnList 等，App 用 v-show 挂载）是在**自己的 onMounted** 里发首屏
  // 请求的，而 IPC 接收器要到**父组件 App 的 onMounted** 才注册（子先挂载、父后挂载）。
  // 控制器已在运行时（开发环境的常态），回包会在注册完成前几毫秒到达渲染层 → 直接被丢弃，
  // 而首屏请求只有那一次 ⇒「POC模板列表」「漏洞模版」首次打开恒为空，必须用户手点一次
  // 「搜索」重新发请求才出数据。此处注册完成后补一次广播，让这些组件自己补拉首屏。
  // 必须放在**所有**监听注册之后：早于 onReceiveGoData 广播则补拉的回包同样会丢。
  eventBus.emit('tcp-listeners-ready');

}

onMounted(async (): Promise<void> => {
  initTcpListeners();

  // AI 报告「重放」联动（2026-08-29）：AiAgentPanel 发送 HTTP 交互到重放模块后跳到 tab 5
  window.addEventListener('ai-goto-replay', aiGotoReplayHandler);
  // 跨任务历史跳转（2026-11-07）：漏洞详情「历史」弹窗点击任务名 → 打开该任务扫描结果
  window.addEventListener('goto-task-result', gotoTaskResultHandler);

  // 拦截数据包右键「发送到爆破列表」（2026-10-05 建立；3.538 起改由 App 统一仲裁落点：
  //   静态爆破步骤①空 → 静态吸收；否则空动态实例吸收；都非空 → 树上新建动态爆破页签）。
  window.addEventListener('ai-goto-brute', aiGotoBruteHandler);
  eventBus.on('newTask:sendToBrute', handleSendToBrute);

  // 资产收集插件 → 新建Web任务（2026-09-26）：插件页 SDK tss.webTask.sendUrls(urls) 触发，
  // 宿主切到「新建Web任务」页签（tab 3）；URL 本体由 NewWebTask 监听同一事件暂存并自动导入
  window.addEventListener('tss-host:webtask-urls', webTaskUrlsHandler);

  // 扫描结果树右键「跳转到POC模板列表」（2026-09-24）：App.vue 只负责切页签，
  // 带参搜索由 VulnList 自己订阅同一事件处理（`eventBus.emit` 在同一 tick 内先于本监听派发顺序无关，
  // 因为 VulnList 是 v-show 常驻挂载、始终在监听）。
  eventBus.on('jump-to-poc-template', gotoPocTemplateHandler);

  window.api?.onLanguageChange((language: string) => {
    changeLanguageCC(language);
  });

  // 静态挂载声明：请求控制器本地插件列表（回包在 initTcpListeners 分发到 onLocalList）
  loadStaticMounts();

  // 插件对账调用点见下方 loadPlugins() 之后：目录指纹采集不依赖加载结果，但清完本地副本
  // 要立刻刷新界面（页签/挂载入口），放在插件清单就绪之后时序最稳（2026-09-28 调整：
  // 此前放在这里，早于 loadPlugins()，上报的清单恒为空 → 控制器算不出任何差异）。

  // 「关于」菜单（2026-09-24）：主进程只发事件，弹窗在这里打开（文案随界面语言实时切换）
  window.api?.onShowAbout(() => {
    aboutVisible.value = true;
  });

  // 「关于 → 帮助」（2026-10-20）：重新打开首次使用指引。
  // 首次自动弹过后（走完或跳过）不再自动出现，这里给用户一个随时重看的稳定入口。
  window.api?.onShowOnboardingGuide(() => {
    onAboutOpenGuide();
  });

  // 「关于 → 检查更新」（2026-09-25）：切到升级面板并立刻检查一次
  // （不自己发请求：检查/下载/校验/退出全在主进程，渲染层只驱动界面）
  window.api?.onShowUpdateCheck(() => {
    gotoUpdateCenter('check');
  });

  // 升级事件：只有**后台**检查命中新版本时才弹提醒（manual 为真的手动检查结果已画在面板上）。
  // 2026-11-05：开启「自动下载」时，后台检查先静默下载，**下载完成后再弹**
  // （check-result 带 autoDownloading 标记时跳过；随后由 download-ready 触发）。
  updateEventOff = window.api?.onUpdateEvent((e: any) => {
    if (!e) return;
    if (e.type === 'download-ready') {
      if (e.manual) return;
      if (e.result?.status !== 'update-available') return;
      updatePromptResult.value = e.result;
      updatePromptVisible.value = true;
      return;
    }
    if (e.type !== 'check-result') return;
    if (e.manual) return;
    if (e.result?.status !== 'update-available') return;
    if (e.autoDownloading) return; // 等下载完成（download-ready）再提醒
    updatePromptResult.value = e.result;
    updatePromptVisible.value = true;
  });

  window.api?.onOpenProject((file: any) => {
    console.log('Opened project:', file);
  });

  window.api?.onReceive((data: any) => {
    console.log('vue3收到 clearGlobalAlert')
    serverResponse.value = data;
  });

  // 外部插件系统：初始化桥 + 加载插件清单（只有 manifest 校验通过的插件会生成 tab）
  initPluginHost();
  await loadPlugins();
  plugins.value = getEnabledPlugins();
  attachMessageListener();
  // 插件清单就绪（2026-09-26）：插件商店面板监听此事件刷新 已安装/启用状态（避免挂载竞态）
  window.dispatchEvent(new CustomEvent('tss-plugins-loaded'));

  // 插件目录指纹对账（2026-09-28 移到此处）：采集 plugins/ 一级子目录内容指纹上报控制器，
  // 控制器按 CtlConfig/plugins 基准回 deleted/unknown/stale，主进程清本地副本。
  // 放在 loadPlugins() 之后是为了"清完立即刷新页签/挂载入口"，实际指纹与加载无关。
  void syncGuiPartsReconcile();

  // 商店 GUI 插件安装完成后：重新扫描并刷新插件 tab
  window.api?.onPluginInstalled(async () => {
    await loadPlugins();
    refreshPluginTabs();
    // 插件清单已变化：通知商店面板重读「已安装」集合（2026-09-27）
    window.dispatchEvent(new CustomEvent('tss-plugins-loaded'));
    // 静态挂载入口同步刷新（2026-09-27）：未安装插件已不再显示入口，新装插件装完必须立即可见
    loadStaticMounts();
  });

  // 插件卸载联动（2026-09-27 主题框架 + 插件清单）：移除该插件注册的主题、清掉残留的
  // 桥会话/挂载入口/iframe 绑定，并刷新插件页签与静态挂载入口。
  // 2026-09-27 补：此前只移除主题，卸载后插件页签与「动态插件」入口仍留在界面上。
  window.api?.onPluginUninstalled(async (p: any) => {
    const pid = p?.uuid || p?.pluginId || '';
    try { unregisterPluginThemes(pid); } catch { /* 忽略 */ }
    await loadPlugins();
    refreshPluginTabs();
    loadStaticMounts();
    window.dispatchEvent(new CustomEvent('tss-plugins-loaded'));
  });

  // 插件停用/启用变化（2026-09-26 插件商店右键）：刷新插件页签 + 重拉静态挂载（停用插件不再显示入口）
  window.addEventListener('tss-plugin-enabled-changed', pluginEnabledChangedHandler);

  window.api?.vueLoadOk();
  // appReady 门控（2026-10-04）：首次启动必须先同意《用户协议》《隐私政策》
  // （不同意则退出），同意后再进启动画面，画面结束时才发 appReady → 主进程建 TCP。
  // "先同意、后联网"：同意前不建立与控制器的连接（本机三端进程由主进程拉起，属本地行为）。
  await checkLegalGate();
});

/** 插件启用状态变化后刷新插件 tab 列表 */
function refreshPluginTabs(): void {
  plugins.value = getEnabledPlugins();
  // 越界保护：selectedTab 指向已消失的插件页签（18..18+N 区间）时回总览
  const idx = selectedTab.value - 18;
  if (selectedTab.value >= 18 && idx >= plugins.value.length) selectTab(0);
}

/** 插件停用/启用事件（PluginStorePanel 右键派发）：刷新页签 + 静态挂载按启用状态过滤 */
function pluginEnabledChangedHandler(): void {
  refreshPluginTabs();
  loadStaticMounts();
}

/** AI 报告「重放」联动：跳到数据包重放模块 tab（2026-09-13 修复：重放是 tab 6） */
function aiGotoBruteHandler(): void {
  // 3.538：切到 handleSendToBrute 刚仲裁出的落点（静态 8100 或动态 5000+ 段）；
  // 无仲裁上下文（直接调）时保持 8100。同一 tick 内先 eventBus.emit 后本事件，顺序稳定。
  selectTab(lastBruteTab);
}

function aiGotoReplayHandler(): void {
  // 此前误跳 tab 5（漏洞管理，含 POC 模板列表），表现为"点重放却跳到 POC 模板列表"；
  // 数据包重放对应 App.vue 的 ReplayModule 与 TreeComponent「数据包重放」菜单，均为 tab 6。
  selectTab(6);
}

/** 扫描结果树右键「跳转到POC模板列表」（2026-09-24）：切到漏洞管理页（tab 5）。
 *  带参搜索由 VulnList 自己订阅同一事件完成 —— 它用 v-show 常驻挂载、始终在监听，
 *  故这里只负责切页签，无需 ref 调用。 */
function gotoPocTemplateHandler(): void {
  selectTab(5);
}

/** 资产收集插件 → 新建Web任务（2026-09-26）：只切页签，URL 本体由 NewWebTask 处理（tab 3 = 新建Web任务） */
function webTaskUrlsHandler(): void {
  selectTab(3);
}

// ───────────────────────── 「发送到爆破列表」统一仲裁（3.538） ─────────────────────────

/**
 * eventBus『newTask:sendToBrute』的唯一接收方：多实例后事件是广播，落点由这里仲裁——
 *   1. 静态爆破（tab 8100）步骤①为空 → 吸收，切静态；
 *   2. 否则第一个步骤①为空的动态实例吸收，切该实例；
 *   3. 都非空 → 新建动态爆破页签（左侧树带「爆破」徽章，5000+ 段）并吸收。
 * 切页签由发送端随后派发的 window『ai-goto-brute』完成（lastBruteTab 已在本函数定好，
 * 同一 tick 内先 emit 后 dispatch，顺序稳定）。
 */
function handleSendToBrute(payload: any): void {
  const sb: any = staticBruteRef.value;
  if (sb?.acceptBrutePacket?.(payload)) {
    lastBruteTab = 8100;
    return;
  }
  for (let i = 0; i < viewingBrutes.value.length; i++) {
    const inst: any = dynamicBruteRefs.get(viewingBrutes.value[i].TaskIde);
    if (inst?.acceptBrutePacket?.(payload)) {
      lastBruteTab = BRUTE_DYNAMIC_BASE + i;
      return;
    }
  }
  bruteSeq += 1;
  viewingBrutes.value.push({
    TaskIde: 'brute-' + bruteSeq,
    taskName: t('Tree.Menu.BruteForce') + ' ' + bruteSeq,
    packet: payload,
  });
  lastBruteTab = BRUTE_DYNAMIC_BASE + (viewingBrutes.value.length - 1);
}

/** 动态爆破实例 ref 收集（模板 :ref 回调；卸载时 Vue 以 null 回调 → 清理） */
function registerDynamicBrute(ide: string, el: any): void {
  if (el) dynamicBruteRefs.set(ide, el);
  else dynamicBruteRefs.delete(ide);
}

/** 关闭动态爆破页签（树上 ×）：照 closeScanResult 做 selectedTab 修正 */
function closeBrute(ide: string): void {
  const index: number = viewingBrutes.value.findIndex((b: any) => b.TaskIde === ide);
  if (index === -1) return;
  dynamicBruteRefs.delete(ide);
  const base = BRUTE_DYNAMIC_BASE;
  if (selectedTab.value === base + index) {
    selectedTab.value = 8100; // 关的是当前页 → 回静态爆破列表
  } else if (selectedTab.value > base + index && selectedTab.value < base + 1000) {
    selectedTab.value -= 1;   // 修正后续动态页签索引
  }
  viewingBrutes.value.splice(index, 1);
}

onUnmounted((): void => {
  // 确保拖动事件在组件销毁时被清理
  document.removeEventListener('mousemove', onSidebarResize);
  document.removeEventListener('mouseup',   onSidebarResizeEnd);
  // 清理 AI 重放联动监听
  window.removeEventListener('ai-goto-replay', aiGotoReplayHandler);
  window.removeEventListener('goto-task-result', gotoTaskResultHandler);
  // 清理「发送到爆破列表」联动监听（2026-10-05）
  window.removeEventListener('ai-goto-brute', aiGotoBruteHandler);
  // 清理资产收集 → 新建Web任务联动监听（2026-09-26）
  window.removeEventListener('tss-host:webtask-urls', webTaskUrlsHandler);
  // 清理插件停用/启用联动监听（2026-09-26）
  window.removeEventListener('tss-plugin-enabled-changed', pluginEnabledChangedHandler);
  // 清理「跳转到POC模板列表」联动监听
  eventBus.off('jump-to-poc-template', gotoPocTemplateHandler);
  // 清理「发送到爆破列表」统一仲裁监听（3.538）
  eventBus.off('newTask:sendToBrute', handleSendToBrute);
  // 清理插件消息监听
  detachMessageListener();
  // 清理升级事件监听（2026-09-25）
  if (updateEventOff) {
    updateEventOff();
    updateEventOff = null;
  }
});
</script>


<style>
/* ==================== 基础重置（必须全局，不能 scoped）====================
   2026-10-24 布局散架根修复：此前这条规则写在 <style scoped> 里，Vue 会编译成
   `html[data-v-xxx], body[data-v-xxx]` —— html/body 元素上没有 data-v 属性，
   规则**从未命中**（实测 body overflow=visible）。后果：任何组件内容一旦超出
   视口（扫描结果大数据态的宽表格/长报文最易触发），整个文档出现滚动条，用户
   一滚动 → 左侧树形菜单滚出视野、TitleBar 滚走、底部状态条错位——表现为
   "只剩扫描结果面板、状态条跑到顶部"。恢复全局 overflow:hidden 后，文档级
   滚动被根除，溢出只可能出现在各面板自身的滚动容器内。 */
html, body {
  height: 100%;
  margin: 0;
  padding: 0;
  overflow: hidden;
}
</style>

<style scoped>
/* ==================== 基础重置 ==================== */
/* ⚠ html/body 的 overflow 防护已上移到上方全局 <style>（scoped 无法命中
   html/body，见上方说明）；此处保留占位注释防止回填。 */

/* ==================== 主容器：垂直 flex，状态栏固定在底部 ==================== */
.app-main-container {
  /* 上下两条固定横条的尺寸集中在这里（子组件与面板高度都用这套变量，避免多处写死数字漂移）：
     --titlebar-height：自绘标题栏，与 TitleBar.vue 里的 height 一致（无边框窗口没有原生标题栏）；
     --statusbar-height：底部状态栏，与 StatusBar.vue 的 .status-bar-container 高度一致。

      */
  --titlebar-height: 40px;
  --statusbar-height: 24px;

  display: flex;
  flex-direction: column;
  height: 100vh;
  width: 100vw;
  overflow: hidden;
  box-sizing: border-box;
}

/* ==================== 内容区（菜单 + 分隔条 + 功能区） ==================== */
.content-with-menu {
  flex: 1;
  display: flex;
  flex-direction: row;
  overflow: hidden;
  min-height: 0; /* 关键：允许 flex 子项收缩 */
}

/* ==================== 左侧菜单 ==================== */
.menu-sidebar {
  /* 宽度完全由 JS :style 控制，CSS 不写死任何宽度 */
  flex-shrink: 0;
  min-width: 0;           /* 允许收缩到 0 */
  display: flex;
  flex-direction: column;
  overflow: hidden;       /* 滚动交由 .menu-tree-wrap 处理，底部固定用户中心 */
  overflow-x: hidden;     /* 不允许横向溢出 */
  background: #ffffff;
  /* 折叠/展开时的过渡动画 */
  transition: width 0.22s cubic-bezier(0.4, 0, 0.2, 1);
  /* 不加 border-right，边线由 resizer 提供 */
}

/* 折叠时强制裁掉溢出内容 */
.menu-sidebar.sidebar-collapsed {
  overflow: hidden;
}

/* 树形菜单滚动区：占满剩余高度，内容过长时内部滚动 */
.menu-tree-wrap {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
}
.menu-tree-wrap::-webkit-scrollbar { width: 5px; }
.menu-tree-wrap::-webkit-scrollbar-thumb { background: #adb5bd; border-radius: 3px; }
.menu-tree-wrap::-webkit-scrollbar-thumb:hover { background: #868e96; }

/* 左侧菜单滚动条 */
.menu-sidebar::-webkit-scrollbar { width: 5px; }
.menu-sidebar::-webkit-scrollbar-track { background: #f1f3f5; }
.menu-sidebar::-webkit-scrollbar-thumb {
  background: #adb5bd;
  border-radius: 3px;
}
.menu-sidebar::-webkit-scrollbar-thumb:hover { background: #868e96; }

/* ==================== 拖动分隔条（content-with-menu 直接子元素） ==================== */
.sidebar-resizer {
  width: 4px;          /* 从 8px 改为 4px，更精致 */
  min-width: 4px;
  flex-shrink: 0;
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: col-resize;
  /* 默认接近透明，不抢眼 */
  background: #e1e5e9;
  border-left: none;   /* 去掉两侧边线，改用单色细线 */
  border-right: none;
  transition: background-color 0.2s ease, width 0.15s ease;
  z-index: 10;
}

/* hover 和拖动时高亮 */
.sidebar-resizer:hover {
  width: 5px;
  background: #4a80f0;
}

/* 拖动时变蓝、变宽一点点 */
.sidebar-resizer.is-dragging {
  width: 5px;
  background: #3a6fd8;
}

/* 折叠状态下稍微暗一点 */
.sidebar-resizer.is-collapsed {
  background: #ced4da;
}

/* 拖动时隐藏按钮，避免误触 */
.sidebar-resizer.is-dragging .sidebar-collapse-btn {
  opacity: 0.45;
  pointer-events: none;
}

/* ==================== 折叠/展开按钮（悬浮在分隔条上） ==================== */
.sidebar-collapse-btn {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);

  width: 16px;         /* 比之前小一点 */
  height: 32px;
  padding: 0;

  /* 配色跟树形菜单一致：白底+淡蓝边 */
  background: #ffffff;
  border: 1px solid #d1d5db;
  border-radius: 8px;
  cursor: pointer;

  display: flex;
  align-items: center;
  justify-content: center;

  color: #9ca3af;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.1);
  transition: all 0.18s ease;
  z-index: 20;

  /* 默认隐藏，hover 分隔条时显示 */
  opacity: 0;
}

/* 鼠标悬停在分隔条上时才显示按钮 */
.sidebar-resizer:hover .sidebar-collapse-btn {
  opacity: 1;
}

/* 折叠状态下按钮始终完全显示，方便用户找到它展开 */
.sidebar-resizer.is-collapsed .sidebar-collapse-btn {
  opacity: 1;
  /* 折叠时箭头朝右，提示可以展开 */
  background: #f0f0ff;
  border-color: #c7c5f5;
  color: #4f46e5;
}

.sidebar-resizer.is-collapsed .sidebar-collapse-btn:hover {
  background: #4f46e5;
  border-color: #4f46e5;
  color: #ffffff;
}

/* 按钮 hover：用树形菜单的主色 #4f46e5 */
.sidebar-collapse-btn:hover {
  background: #4f46e5;
  border-color: #4f46e5;
  color: #ffffff;
  box-shadow: 0 2px 8px rgba(79, 70, 229, 0.35);
  transform: translate(-50%, -50%) scale(1.05);
  opacity: 1;
}

/* ==================== 右侧功能区 ==================== */
.function-area {
  flex: 1;
  overflow-y: auto;
  overflow-x: hidden;
  min-width: 0;
  background: #f8f9fa;
  padding: 12px;
  box-sizing: border-box;
}

/* 功能区滚动条 */
.function-area::-webkit-scrollbar { width: 10px; }
.function-area::-webkit-scrollbar-track {
  background: #f1f3f5;
  border-radius: 5px;
}
.function-area::-webkit-scrollbar-thumb {
  background: #adb5bd;
  border-radius: 5px;
  border: 2px solid #f1f3f5;
}
.function-area::-webkit-scrollbar-thumb:hover { background: #868e96; }

/* ==================== 内容面板 ==================== */
.app-content-panel {
  width: 100%;
  /* 高度 = 视口 - 自绘标题栏(40px) - 状态栏(24px) - function-area上下padding(24px)
     （原来少了标题栏那一项：无边框窗口把标题栏变成了应用内部的一行，不减就会溢出 40px） */
  height: calc(100vh - var(--titlebar-height) - var(--statusbar-height) - 24px);
  background: #ffffff;
  border-radius: 8px;
  padding: 4px;
  box-sizing: border-box;
  overflow: hidden;
}

/* ==================== 通用工具类（保持原有，不删） ==================== */
.app-main-container * { box-sizing: border-box; }

.app-main-flex         { display: flex; }
.app-main-flex-column  { flex-direction: column; }
.app-main-full-height  { height: 100%; }

.app-main-content-area {
  flex: 1;
  overflow-y: auto;
  overflow-x: hidden;
  min-width: 0;
  padding: 8px;
  box-sizing: border-box;
  -webkit-overflow-scrolling: touch;
}

.app-main-content-area::-webkit-scrollbar { width: 12px; }
.app-main-content-area::-webkit-scrollbar-track {
  background: #f1f3f5;
  border-radius: 6px;
  margin: 4px 0;
}
.app-main-content-area::-webkit-scrollbar-thumb {
  background: #adb5bd;
  border-radius: 6px;
  border: 3px solid #f1f3f5;
}
.app-main-content-area::-webkit-scrollbar-thumb:hover { background: #868e96; }

.app-main-padding { padding: 2px; }

.status-bar-container {
  height: 24px;
  flex-shrink: 0;
  z-index: 100;
  box-sizing: border-box;
}

/* 对齐 / 间距 / 颜色工具类（全部保留） */
.app-align-items-center     { align-items: center; }
.app-justify-content-center { justify-content: center; }
.app-justify-content-between{ justify-content: space-between; }
.app-margin-end-2   { margin-right: 8px; }
.app-margin-start-2 { margin-left: 8px; }
.app-margin-top-2   { margin-top: 8px; }
.app-margin-bottom-2{ margin-bottom: 8px; }
.app-padding-2 { padding: 8px; }
.app-padding-3 { padding: 12px; }

.app-form-group-main { align-items: center; gap: 8px; margin-bottom: 12px; }

.app-form-control {
  flex: 1; padding: 8px 12px;
  border: 1px solid #dee2e6; border-radius: 4px;
  font-size: 14px; transition: all 0.2s ease;
  background: #ffffff; min-width: 200px;
}
.app-form-control:focus {
  outline: none; border-color: #007bff;
  box-shadow: 0 0 0 2px rgba(0,123,255,0.25);
}
.app-form-control::placeholder { color: #6c757d; opacity: 1; }

.app-form-select {
  padding: 8px 12px; border: 1px solid #dee2e6;
  border-radius: 4px; font-size: 14px;
  background: #ffffff; cursor: pointer; min-width: 120px;
}
.app-form-select:focus {
  outline: none; border-color: #007bff;
  box-shadow: 0 0 0 2px rgba(0,123,255,0.25);
}

.app-label { font-weight: 600; color: #495057; font-size: 14px; white-space: nowrap; flex-shrink: 0; }

/* 按钮系列（全部保留） */
.app-btn {
  display: inline-flex; align-items: center; justify-content: center; gap: 6px;
  padding: 8px 16px; border: 1px solid #dee2e6; border-radius: 4px;
  font-weight: 500; font-size: 14px; cursor: pointer;
  transition: all 0.2s ease; background: #ffffff; color: #495057;
  text-decoration: none; white-space: nowrap; flex-shrink: 0;
}
.app-btn:hover:not(:disabled) { background: #f8f9fa; border-color: #adb5bd; }
.app-btn:disabled { opacity: 0.6; cursor: not-allowed; }
.app-btn:focus { outline: none; box-shadow: 0 0 0 2px rgba(0,123,255,0.25); }

.app-btn-primary   { background: #007bff; color: white; border-color: #007bff; }
.app-btn-primary:hover:not(:disabled)   { background: #0056b3; border-color: #0056b3; }
.app-btn-secondary { background: #6c757d; color: white; border-color: #6c757d; }
.app-btn-secondary:hover:not(:disabled) { background: #545b62; border-color: #545b62; }
.app-btn-success   { background: #28a745; color: white; border-color: #28a745; }
.app-btn-success:hover:not(:disabled)   { background: #218838; border-color: #218838; }
.app-btn-warning   { background: #ffc107; color: #212529; border-color: #ffc107; }
.app-btn-warning:hover:not(:disabled)   { background: #e0a800; border-color: #e0a800; }
.app-btn-danger    { background: #dc3545; color: white; border-color: #dc3545; }
.app-btn-danger:hover:not(:disabled)    { background: #c82333; border-color: #c82333; }
.app-btn-info      { background: #17a2b8; color: white; border-color: #17a2b8; }
.app-btn-info:hover:not(:disabled)      { background: #138496; border-color: #138496; }
.app-btn-light     { background: #f8f9fa; color: #212529; border-color: #f8f9fa; }
.app-btn-light:hover:not(:disabled)     { background: #e2e6ea; border-color: #dae0e5; }
.app-btn-dark      { background: #343a40; color: white; border-color: #343a40; }
.app-btn-dark:hover:not(:disabled)      { background: #23272b; border-color: #1d2124; }
.app-btn-sm { padding: 6px 12px; font-size: 12px; }
.app-btn-lg { padding: 12px 24px; font-size: 16px; }

/* 动态插件 */
.app-dynamic-plus { width: 100%; height: 100%; overflow: hidden; }
.app-dynamic-plus h2 { margin: 0 0 16px; padding: 0; font-size: 24px; font-weight: 600; color: #212529; }
.app-dynamic-plus hr { margin: 16px 0; border: none; border-top: 1px solid #dee2e6; }
.app-dynamic-plus p  { margin: 0 0 16px; color: #6c757d; font-size: 14px; line-height: 1.5; }
.app-dynamic-plus iframe { border: 1px solid #dee2e6; border-radius: 4px; }

/* 文字工具类 */
.app-text-center  { text-align: center; }
.app-text-left    { text-align: left; }
.app-text-right   { text-align: right; }
.app-text-muted   { color: #6c757d; }
.app-text-primary { color: #007bff; }
.app-text-success { color: #28a745; }
.app-text-warning { color: #ffc107; }
.app-text-danger  { color: #dc3545; }
.app-text-info    { color: #17a2b8; }

/* 显示工具类 */
.app-d-none        { display: none !important; }
.app-d-block       { display: block !important; }
.app-d-inline      { display: inline !important; }
.app-d-inline-block{ display: inline-block !important; }
.app-d-flex        { display: flex !important; }
.app-d-inline-flex { display: inline-flex !important; }

.app-container-fluid { padding: 0; width: 100%; max-width: 100%; }
.app-main-container > * { flex-shrink: 0; }
/* overflow 只钳横向（2026-10-30）：原先 shorthand hidden 连纵向一起钳，且本规则在组件样式之后加载，
   与面板根 .hs-panel[data-v] 的 overflow-y:auto 同特异度打平后必胜——主机扫描等面板内部滚动被无声掐死。 */
.app-content-panel > *  { max-width: 100%; overflow-x: hidden; }
.settings-content::-webkit-scrollbar-thumb:hover { background: #868e96; }

/* ==================== 响应式：只调 padding，不写死菜单宽度 ==================== */
@media (max-width: 1200px) {
  .function-area { padding: 10px; }
}

@media (max-width: 992px) {
  .function-area    { padding: 8px; }
  .app-content-panel{ padding: 6px; }
}

@media (max-width: 768px) {
  .function-area    { padding: 6px; }
  .app-content-panel{ padding: 10px; }
}

@media (max-width: 480px) {
  .app-main-padding  { padding: 6px; }
  .app-form-control  { min-width: 120px; }
  .app-btn           { padding: 6px 10px; font-size: 12px; }
  .app-margin-end-2  { margin-right: 4px; }
}
</style>
