<!-- TreeComponent.vue -->
<template>
  <div class="sidebar-container">
    <!-- 主标题 -->
    <div class="sidebar-header" @click="toggleAll">
      <div class="icon-placeholder">T</div>
      <span class="sidebar-header-text">TestSecScan</span>
      <svg class="expand-icon" :class="{ expanded: allExpanded }" viewBox="0 0 20 20" fill="currentColor">
        <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
      </svg>
    </div>

    <!-- 测试汇总 -->
    <div class="menu-section">
      <div class="menu-header" :class="{ expanded: expandedNodes['Test_Summary'] }" @click="toggleNode('Test_Summary')">
        <div class="icon-placeholder folder">F</div>
        <span class="menu-title">{{ cn.TestResults }}</span>
        <svg class="expand-icon" viewBox="0 0 20 20" fill="currentColor">
          <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
        </svg>
      </div>

      <div class="submenu" :class="{ expanded: expandedNodes['Test_Summary'] }">
        <div class="submenu-item" @click="selectTab(0)" :class="{ active: selectedTab === 0 }">
          <div class="icon-placeholder func">R</div>
          <span class="submenu-text">{{ cn.SystemOverview }}</span>
        </div>
      </div>



      <div class="submenu" :class="{ expanded: expandedNodes['Test_Summary'] }">
        <div class="submenu-item" @click="selectTab(1)" :class="{ active: selectedTab === 1 }">
          <div class="icon-placeholder func">R</div>
          <span class="submenu-text">{{ cn.ScanResults }}</span>
        </div>

        <!-- 动态扫描结果列表 -->
        <div
            v-for="(result, index) in viewingScanResults"
            :key="'scan-' + result.TaskIde"
            class="submenu-item scan-result-item"
            :class="{ active: selectedTab === 2000 + index }"
            @click="selectTab(2000 + index)"
        >
          <!-- 结果来源胶囊（2026-09-23）：原先的字母方块 S 分不清是扫描结果还是审计结果，改「扫描」胶囊 -->
          <span class="node-badge node-badge-scan">{{ $t('Tree.Badge.Scan') }}</span>
          <span class="submenu-text scan-result-name">{{ result.taskName }}</span>
          <button
              class="close-scan-btn"
              @click.stop="handleCloseScanResult(result.TaskIde)"
              :title="$t('Tree.Hint.CloseScanResult')"
          >
            ×
          </button>
        </div>

        <!-- 动态主机资产列表（任务列表右键「查看主机资产」打开，6000+ 序号，2026-10-24） -->
        <div
            v-for="(result, index) in viewingHostAssets"
            :key="'hostasset-' + result.TaskIde"
            class="submenu-item scan-result-item"
            :class="{ active: selectedTab === 6000 + index }"
            @click="selectTab(6000 + index)"
        >
          <span class="node-badge node-badge-host">{{ $t('Tree.Badge.HostAsset') }}</span>
          <span class="submenu-text scan-result-name">{{ result.taskName }}</span>
          <button
              class="close-scan-btn"
              @click.stop="handleCloseHostAssets(result.TaskIde)"
              :title="$t('Tree.Hint.CloseHostAssets')"
          >
            ×
          </button>
        </div>

        <!-- 动态代码审计结果列表（任务列表右键「查看代码审计结果」打开，4000+ 序号） -->
        <div
            v-for="(result, index) in viewingCaResults"
            :key="'ca-' + result.TaskIde"
            class="submenu-item scan-result-item"
            :class="{ active: selectedTab === 4000 + index }"
            @click="selectTab(4000 + index)"
        >
          <!-- 结果来源胶囊（2026-09-23）：与扫描结果区分开 -->
          <span class="node-badge node-badge-ca">{{ $t('Tree.Badge.Ca') }}</span>
          <span class="submenu-text scan-result-name">{{ result.taskName }}</span>
          <button
              class="close-scan-btn"
              @click.stop="handleCloseCaResult(result.TaskIde)"
              :title="$t('Tree.Hint.CloseCaResult')"
          >
            ×
          </button>
        </div>

        <!-- 动态 AI 渗透历史列表（任务列表右键「查看AI渗透历史」打开其 7000+ 聚焦副本页签，2026-09-23） -->
        <div
            v-for="(result, index) in viewingAiHistory"
            :key="'ai-' + result.TaskIde"
            class="submenu-item scan-result-item"
            :class="{ active: selectedTab === 7000 + index }"
            @click="selectTab(7000 + index)"
        >
          <span class="node-badge node-badge-ai">{{ $t('Tree.Badge.Ai') }}</span>
          <span class="submenu-text scan-result-name">{{ result.taskName }}</span>
          <button
              class="close-scan-btn"
              @click.stop="handleCloseAiHistory(result.TaskIde)"
              :title="$t('Tree.Hint.CloseAiHistory')"
          >
            ×
          </button>
        </div>

        <!-- 动态任务详情列表（任务列表右键「查看详情」打开其 8000+ 页签，2026-12-16） -->
        <div
            v-for="(result, index) in viewingTaskDetails"
            :key="'taskdetail-' + result.TaskIde"
            class="submenu-item scan-result-item"
            :class="{ active: selectedTab === 8000 + index }"
            @click="selectTab(8000 + index)"
        >
          <span class="node-badge node-badge-detail">{{ $t('Tree.Badge.Detail') }}</span>
          <span class="submenu-text scan-result-name">{{ result.taskName }}</span>
          <button
              class="close-scan-btn"
              @click.stop="handleCloseTaskDetail(result.TaskIde)"
              :title="$t('Tree.Hint.CloseTaskDetail')"
          >
            ×
          </button>
        </div>
      </div>


    </div>

    <!-- Web扫描数据 -->
    <div class="menu-section">
      <div class="menu-header" :class="{ expanded: expandedNodes['Web_Scan_Data'] }" @click="toggleNode('Web_Scan_Data')">
        <div class="icon-placeholder folder">W</div>
        <span class="menu-title">{{ cn.webScanData }}</span>
        <svg class="expand-icon" viewBox="0 0 20 20" fill="currentColor">
          <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
        </svg>
      </div>
      <div class="submenu" :class="{ expanded: expandedNodes['Web_Scan_Data'] }">
        <div class="submenu-item" @click="selectTab(3)" :class="{ active: selectedTab === 3 }">
          <div class="icon-placeholder func">T</div>
          <span class="submenu-text">{{ cn.NewWebScanTask }}</span>
        </div>

        <!-- 动态编辑任务列表 -->
        <div
            v-for="(task, index) in editingTasks"
            :key="'edit-' + task.TaskIde"
            class="submenu-item editing-task-item"
            :class="{ active: selectedTab === 1000 + index }"
            @click="selectTab(1000 + index)"
        >
          <!-- 编辑态胶囊（2026-10-14）：原先是 20×20 的字母方块 S，与左侧其它「S/T/V」图标
               长得一样，用户看不出这条是"正在编辑的任务"（用户报障）。改为文字胶囊后一眼可辨，
               与「扫描结果 / 代码审计 / AI 渗透历史 / 爆破列表」四个动态节点同一范式。 -->
          <span class="node-badge node-badge-edit">{{ $t('Tree.Badge.Edit') }}</span>
          <span class="submenu-text editing-task-name">{{ task.TaskName }}</span>
          <button
              class="close-edit-btn"
              @click.stop="handleCloseEditTask(task.TaskIde)"
              :title="$t('Tree.Hint.CloseEditing')"
          >
            ×
          </button>
        </div>

        <!-- 主机扫描（2026-10-24，tab 8300）：位置在「新建Web任务」编辑段与「指纹识别」之间（用户指定）。
             静态页签取高位段 8300，避开 18+ 插件动态段与 1000/2000/3000/4000/5000/7000 多实例段。 -->
        <div class="submenu-item" @click="selectTab(8300)" :class="{ active: selectedTab === 8300 }">
          <div class="icon-placeholder func">H</div>
          <span class="submenu-text">{{ $t('GuiHtml.Tree.HostScan') }}</span>
        </div>

        <!-- 任务列表 -->
        <div class="submenu-item" @click="selectTab(4)" :class="{ active: selectedTab === 4 }">
          <div class="icon-placeholder func">T</div>
          <span class="submenu-text">{{ cn.TaskList }}</span>
        </div>

        <!-- 指纹识别（2026-10-23，tab 8200）：位置在「新建Web任务」编辑段与「任务列表」之间（用户指定）。
             静态页签取高位段 8200，避开 18+ 插件动态段与 1000/2000/3000/4000/5000/7000 多实例段。 -->
        <div class="submenu-item" @click="selectTab(8200)" :class="{ active: selectedTab === 8200 }">
          <div class="icon-placeholder func">F</div>
          <span class="submenu-text">{{ $t('GuiHtml.Tree.Fingerprint') }}</span>
        </div>



        <!-- SCA 组件库（2026-10-25，tab 8400）：位置在「任务列表」与「POC模板列表」之间（用户指定，
             由 POC模板列表页内页签迁出为独立页）。静态页签取高位段 8400，避开 18+ 插件动态段
             与 1000/2000/3000/4000/5000/7000 多实例段。 -->
        <div class="submenu-item" @click="selectTab(8400)" :class="{ active: selectedTab === 8400 }">
          <div class="icon-placeholder func">S</div>
          <span class="submenu-text">{{ $t('GuiHtml.Tree.ScaLib') }}</span>
        </div>

        <!-- CVE 漏洞库（2026-10-25，tab 8500）：用户指定位置在「SCA库」与「POC模板列表」之间；
             数据源为控制器本地 CVE 库（云端 TestSecVulnService 每日同步、控制器拉取落地），
             供主机扫描/Web 扫描做产品版本匹配。 -->
        <div class="submenu-item" @click="selectTab(8500)" :class="{ active: selectedTab === 8500 }">
          <div class="icon-placeholder func">C</div>
          <span class="submenu-text">{{ $t('GuiHtml.Tree.CveLib') }}</span>
        </div>

        <!-- 代码审计规则库：规则列表/新建规则(多语言)/关联规则/误报规则 -->
        <div class="submenu-item" @click="selectTab(10)" :class="{ active: selectedTab === 10 }">
          <div class="icon-placeholder func">C</div>
          <span class="submenu-text">{{ $t('CaAudit.Title') }}</span>
        </div>

        <div class="submenu-item" @click="selectTab(5)" :class="{ active: selectedTab === 5 }">
          <div class="icon-placeholder func">V</div>
          <span class="submenu-text">{{ cn.VulnList }}</span>
        </div>
      </div>
    </div>

    <!-- 专项漏洞 -->
    <div class="menu-section">
      <div class="menu-header" :class="{ expanded: expandedNodes['Special_vulnerabilities'] }" @click="toggleNode('Special_vulnerabilities')">
        <div class="icon-placeholder folder">S</div>
        <span class="menu-title">{{ cn.SpecialVulnerabilities }}</span>
        <svg class="expand-icon" viewBox="0 0 20 20" fill="currentColor">
          <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
        </svg>
      </div>

      <div class="submenu" :class="{ expanded: expandedNodes['Special_vulnerabilities'] }">
        <div class="submenu-item" @click="selectTab(6)" :class="{ active: selectedTab === 6 }">
          <div class="icon-placeholder func">C</div>
          <span class="submenu-text">{{ $t('Tree.Menu.Replay') }}</span>
        </div>

        <!-- 爆破列表（2026-10-05 新增，tab 8100）：位置紧贴「数据包重放」下方。
             取 8100 而非 18+：18 之后是插件动态段（数量不定），1000/2000/3000/4000/7000
             是多实例编辑段，都不能占用。 -->
        <div class="submenu-item" @click="selectTab(8100)" :class="{ active: selectedTab === 8100 }">
          <div class="icon-placeholder func">B</div>
          <span class="submenu-text">{{ $t('Tree.Menu.BruteForce') }}</span>
        </div>

        <!-- 压力测试/压测报告 独立树入口已撤（2026-10-30，用户需求）：
             压力测试完全并入「爆破列表」（tab 8100）—— 请求模板 = 当前报文（①）、
             负载模型在②Payload 设置、成功判定在③返回包处理、多节点自动分布在①执行栏、
             启动走①「立即执行」下方的压测模式开关；任务列表与最终报告在爆破列表第⑤页签。 -->

        <!-- 动态爆破列表（3.538）：其他面板右键「发送到爆破列表」时静态爆破步骤①已有内容 →
             新建动态实例（5000+ 段），这里挂「爆破」徽章节点，效果同「查看扫描结果」的 2000+ 段。
             数据纯内存，重启清空。 -->
        <div
            v-for="(b, index) in viewingBrutes"
            :key="'brute-' + b.TaskIde"
            class="submenu-item scan-result-item"
            :class="{ active: selectedTab === 5000 + index }"
            @click="selectTab(5000 + index)"
        >
          <span class="node-badge node-badge-brute">{{ $t('Tree.Badge.Brute') }}</span>
          <span class="submenu-text scan-result-name">{{ b.taskName }}</span>
          <button
              class="close-scan-btn"
              @click.stop="handleCloseBrute(b.TaskIde)"
              :title="$t('Tree.Hint.CloseBrute')"
          >
            ×
          </button>
        </div>

        <div class="submenu-item" @click="selectTab(7)" :class="{ active: selectedTab === 7 }">
          <div class="icon-placeholder func">C</div>
          <span class="submenu-text">{{ cn.PathScan }}</span>
        </div>

        <div class="submenu-item" @click="selectTab(8)" :class="{ active: selectedTab === 8 }">
          <div class="icon-placeholder func">L</div>
          <span class="submenu-text">{{ $t('Tree.Menu.HookConfig') }}</span>
        </div>

        <!-- 动态全局Hook列表 -->
        <div
            v-for="(task, index) in viewingHookPack"
            :key="'edit-' + task.TaskIde"
            class="submenu-item editing-task-item"
            :class="{ active: selectedTab === 3000 + index }"
            @click="selectTab(3000 + index)"
        >
          <div class="icon-placeholder func">S</div>
          <span class="submenu-text editing-task-name">[Hook]{{ task.TaskName }}</span>
          <button
              class="close-edit-btn"
              @click.stop="handleCloseHookList(task.TaskIde)"
              :title="$t('Tree.Hint.CloseEditing')"
          >
            ×
          </button>
        </div>

        <div class="submenu-item" @click="selectTab(9)" :class="{ active: selectedTab === 9 }">
          <div class="icon-placeholder func">L</div>
          <span class="submenu-text">{{ $t('Tree.Menu.PluginConfig') }}</span>
        </div>
      </div>
    </div>

    <!-- 其他 -->
    <div class="menu-section">
      <div class="menu-header" :class="{ expanded: expandedNodes['other'] }" @click="toggleNode('other')">
        <div class="icon-placeholder folder">O</div>
        <span class="menu-title">{{ cn.Other }}</span>
        <svg class="expand-icon" viewBox="0 0 20 20" fill="currentColor">
          <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
        </svg>
      </div>

      <!-- 编码解码 -->
      <div class="submenu" :class="{ expanded: expandedNodes['other'] }">

        <!-- MCP 接口（tab 9000：静态页签取高位段，避开 18+ 插件动态段与 1000/2000/3000/4000/7000 多实例段） -->
        <div class="submenu-item" @click="selectTab(9000)" :class="{ active: selectedTab === 9000 }">
          <div class="icon-placeholder func">M</div>
          <span class="submenu-text">{{ $t('Tree.Menu.Mcp') }}</span>
        </div>


        <!-- AI渗透测试代理   @click="selectAiAgentTab" -->
        <div class="submenu-item" @click="selectTab(11)" :class="{ active: selectedTab === 11 }">
          <div class="icon-placeholder func">A</div>
          <span class="submenu-text">{{ $t('AiAgent.Page.Title') }}</span>
        </div>

        <!-- 反连平台 -->
        <div class="submenu-item" @click="selectTab(12)" :class="{ active: selectedTab === 12 }">
          <div class="icon-placeholder func">R</div>
          <span class="submenu-text">{{ $t('Tree.Menu.ReversePlatform') }}</span>
        </div>

        <div class="submenu-item" @click="selectTab(13)" :class="{ active: selectedTab === 13 }">
          <div class="icon-placeholder func">E</div>
          <span class="submenu-text">{{ cn.EncodeDecode }}</span>
        </div>
        <!-- 日志 -->
        <div class="submenu-item" @click="selectTab(14)" :class="{ active: selectedTab === 14 }">
          <div class="icon-placeholder func">L</div>
          <span class="submenu-text">{{ cn.Log }}</span>
        </div>

        <!-- 软件升级 -->
        <div class="submenu-item" @click="selectTab(15)" :class="{ active: selectedTab === 15 }">
          <div class="icon-placeholder func">U</div>
          <span class="submenu-text">{{ $t('Update.Tree.Update') }}</span>
        </div>

        <div class="submenu-item" @click="selectTab(16)" :class="{ active: selectedTab === 16 }">
          <div class="icon-placeholder func">D</div>
          <span class="submenu-text">{{ cn.Settings }}</span>
        </div>


      </div>
    </div>

    <!-- 动态插件 -->
    <div class="menu-section">
      <div class="menu-header" :class="{ expanded: expandedNodes['Dynamic_Plugins'] }" @click="toggleNode('Dynamic_Plugins')">
        <div class="icon-placeholder folder">P</div>
        <span class="menu-title">{{ cn.DynamicPlugin }}</span>
        <svg class="expand-icon" viewBox="0 0 20 20" fill="currentColor">
          <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
        </svg>
      </div>
      <div class="submenu" :class="{ expanded: expandedNodes['Dynamic_Plugins'] }">
        <!-- 插件商店 tab 17。
             入口固定在最前，第三方插件（挂载项/已安装页签）一律排在它后面，
             避免插件数量增多后插件商店被挤到分区尾部找不到。 -->
        <div class="submenu-item" @click="selectTab(17)" :class="{ active: selectedTab === 17 }">
          <div class="icon-placeholder func">P</div>
          <span class="submenu-text">{{ $t('common.pluginStore') }}</span>
        </div>
        <!-- 插件代码式挂载项：插件页面调用 tss.mounts.register 声明入口，宿主在此渲染 -->
        <div
            v-for="m in pluginMounts"
            :key="m.pluginId + m.title"
            class="submenu-item"
            @click="openMount(m)"
        >
          <div class="icon-placeholder func">M</div>
          <span class="submenu-text">{{ m.title }}</span>
        </div>
        <!-- 综合外部调用工具（2026-09-26 起为纯插件）：原 8200 硬编码入口删除，
             入口由插件页运行时 tss.mounts.register 注册（见 App.vue openPluginMount）。 -->
        <!-- 资产收集已插件化（2026-09-26）：内置入口删除，入口来自插件包静态挂载声明
             （info.yaml mountPoints.gui=dynamic_plugins）或插件页 tss.mounts.register 动态注册。 -->
        <div v-for="(plugin, index) in plugins" :key="index"
             class="submenu-item"
             @click="selectTab(index + 18)"
             :class="{ active: selectedTab === index + 18 }">
          <div class="icon-placeholder func">{{ plugin.name.charAt(0) }}</div>
          <span class="submenu-text">{{ plugin.name }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, computed, onMounted } from "vue";
import { loadTranslations,LanguageDefData } from "./js/language";
import { $alert } from '@/components/js/utils/alert';//全局弹窗


const { t } = useI18n()
interface EditingTask {
  TaskIde: string
  TaskName: string
}

interface HookPack {
  TaskIde: string
  TaskName: string
}


interface ScanResult {
  TaskIde: string
  taskName: string
}

// 定义 props
const props = withDefaults(
    defineProps<{
      expandedNodes: Record<string, boolean>
      selectedTab: number
      editingTasks: EditingTask[]
      viewingScanResults: ScanResult[]
      viewingHostAssets: ScanResult[]
      viewingCaResults: ScanResult[]
      viewingAiHistory: ScanResult[]
      viewingTaskDetails: ScanResult[]
      viewingHookPack: HookPack[]
      viewingBrutes: ScanResult[]
      pluginMounts: Array<{ pluginId: string; title: string; open: string }>
      plugins: Array<{ pluginId: string; name: string }>
    }>(),
    {
      editingTasks: () => [],
      viewingScanResults: () => [],
      viewingHostAssets: () => [],
      viewingCaResults: () => [],
      viewingAiHistory: () => [],
      viewingTaskDetails: () => [],
      viewingHookPack: () => [],
      viewingBrutes: () => [],
      pluginMounts: () => [] as Array<{ pluginId: string; title: string; open: string }>,
      plugins: () => [] as Array<{ pluginId: string; name: string }>
    }
)

/*const props = defineProps({
  expandedNodes: {
    type: Object,
    required: true
  },
  selectedTab: {
    type: Number,
    required: true
  },
  editingTasks: {
    type: Array,
    default: () => []
  },
  viewingScanResults: {
    type: Array,
    default: () => []
  }
});*/

// 定义 emits
const emit = defineEmits(["selectTab", "toggleNode", "closeEditTask", "closeScanResult", "closeHostAssets", "closeCaResult", "closeAiHistory", "closeTaskDetail", "closeHookList", "closeBrute", "openPluginMount"]);


const cn = LanguageDefData;

const allExpanded = ref<boolean>(true);

// 真实插件列表（2026-09-27）：由 App.vue 传入 getEnabledPlugins() 的已启用插件
// （原"插件示例1/2/3"演示数据已移除——安装的插件直接出现在树形菜单中可点击打开）
const plugins = computed<Array<{ name: string }>>(() =>
  (props.plugins || []).map((p: any) => ({ name: p.name || p.pluginId }))
);

const updateLanguagePack = async (): Promise<void> => {
  const result = await loadTranslations(window.api);
  Object.assign(cn, result);
};

onMounted(async () => {
  await updateLanguagePack();

  if (window.api && window.api?.onLanguageChange) {
    window.api?.onLanguageChange(async (language: any) => {
      console.log("切换语言:", language);
      await updateLanguagePack();
    });
  }
});

function toggleNode(node: any): void {
  emit("toggleNode", node);
}

function selectTab(index: number): void {
  emit("selectTab", index);
}

// 打开插件声明的挂载入口（经方法转发：模板内联 emit('…') 会被 i18n 护栏误判为裸 t()）
function openMount(m: { pluginId: string; open: string }): void {
  emit("openPluginMount", m);
}

// 2026-09-02 修复：点击 AI 渗透代理菜单项时通知 AiAgentPanel 重新拉取节点列表
// —— GUI 重启后控制器虽然会在 GetDefConfig 握手时推一次 GetSetConfig，但若用户切到
// AI 面板较晚（tcpBus 历史缓存超过 MAX_HISTORY=50 被淘汰），下拉会一直显示"无可用 AiAgent"。
// 改用全局事件让 AiAgentPanel 自己决定何时拉，不再依赖缓存。
function selectAiAgentTab(): void {
  window.dispatchEvent(new CustomEvent('ai-tab-selected'))
  emit("selectTab", 16)
}

function toggleAll(): void {
  allExpanded.value = !allExpanded.value;
  Object.keys(props.expandedNodes).forEach((key: string) => {
    emit("toggleNode", key);
  });
}

function handleCloseEditTask(taskId: any): void {
  emit("closeEditTask", taskId);
}

function handleCloseHookList(taskId: any): void {
  emit("closeHookList", taskId);
}

function handleCloseScanResult(resultId: any): void {
  emit("closeScanResult", resultId);
}

/** 动态主机资产节点 ×（2026-10-24） */
function handleCloseHostAssets(resultId: any): void {
  emit("closeHostAssets", resultId);
}

/** 动态爆破列表节点 ×（3.538） */
function handleCloseBrute(ide: any): void {
  emit("closeBrute", ide);
}

function handleCloseCaResult(resultId: any): void {
  emit("closeCaResult", resultId);
}

function handleCloseAiHistory(resultId: any): void {
  emit("closeAiHistory", resultId);
}

/** 动态任务详情节点 ×（2026-12-16） */
function handleCloseTaskDetail(resultId: any): void {
  emit("closeTaskDetail", resultId);
}
</script>

<style scoped>
* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

body {
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;
  background: linear-gradient(135deg, #f0f2f5 0%, #e9ecef 100%);
}


.sidebar-container {
  width: 100%;        /* ← 改为 100%，跟随父容器 menu-sidebar */
  height: 100%;
  /* 其余样式全部不动 */
  background: linear-gradient(180deg, #ffffff 0%, #fafbfc 100%);
  background-image:
      radial-gradient(circle at 25% 25%, rgba(79, 70, 229, 0.02) 0%, transparent 50%),
      radial-gradient(circle at 75% 75%, rgba(6, 182, 212, 0.02) 0%, transparent 50%);
  border-right: 2px solid #e1e5e9;
  padding: 16px 12px 0 12px;
  overflow-y: auto;
  box-shadow: 2px 0 12px rgba(0, 0, 0, 0.08);
  flex-shrink: 0;
  position: relative;
  display: flex;
  flex-direction: column;
}

/* 主内容区域 - 自适应高度 */
.sidebar-content {
  flex: 1;
  min-height: 0; /* 允许收缩 */
  padding-bottom: 20px; /* 底部留少量空间 */
}

/* 顶部装饰线 - 更明显 */
.sidebar-container::before {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 4px;
  background: linear-gradient(90deg, #4f46e5, #06b6d4, #10b981, #f59e0b, #ef4444);
  box-shadow: 0 2px 8px rgba(79, 70, 229, 0.3);
}

.sidebar-header {
  background: linear-gradient(135deg, #ffffff 0%, #f8fafc 100%);
  border: 2px solid #e2e8f0;
  border-radius: 14px;
  padding: 14px 16px;
  margin-bottom: 16px;
  display: flex;
  align-items: center;
  gap: 12px;
  cursor: pointer;
  transition: all 0.3s cubic-bezier(0.4, 0, 0.2, 1);
  position: relative;
  overflow: hidden;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.05);
  flex-shrink: 0; /* 防止被压缩 */
}

.sidebar-header::before {
  content: '';
  position: absolute;
  top: 0;
  left: -100%;
  width: 100%;
  height: 100%;
  background: linear-gradient(90deg, transparent, rgba(79, 70, 229, 0.08), transparent);
  transition: left 0.6s;
}

.sidebar-header:hover::before {
  left: 100%;
}

.sidebar-header:hover {
  transform: translateY(-1px);
  box-shadow: 0 6px 20px rgba(79, 70, 229, 0.12);
  border-color: #4f46e5;
}

.sidebar-header-text {
  font-size: 17px;
  font-weight: 700;
  background: linear-gradient(135deg, #1e293b, #4f46e5);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  background-clip: text;
  flex: 1;
}

.menu-section {
  background: #ffffff;
  border: 1.5px solid #e5e7eb;
  border-radius: 10px;
  margin-bottom: 8px; /* 减少间距 */
  overflow: hidden;
  transition: all 0.3s ease;
  box-shadow: 0 1px 6px rgba(0, 0, 0, 0.04);
  flex-shrink: 0; /* 防止被压缩 */
}

/* 最后一个menu-section移除底部margin */
.menu-section:last-child {
  margin-bottom: 0;
}

.menu-section:hover {
  box-shadow: 0 3px 12px rgba(0, 0, 0, 0.08);
  border-color: #d1d5db;
  transform: translateY(-1px);
}

.menu-section:focus-within {
  border-color: #4f46e5;
  box-shadow: 0 0 0 3px rgba(79, 70, 229, 0.1);
}

.menu-header {
  padding: 6px 6px;
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  transition: all 0.2s ease;
  position: relative;
  background: linear-gradient(135deg, #fafbfc 0%, #ffffff 100%);
  border-bottom: 1px solid transparent;
}

.menu-header:hover {
  background: linear-gradient(135deg, #f1f5f9 0%, #f8fafc 100%);
  border-bottom-color: #e5e7eb;
}

.menu-header.expanded {
  background: linear-gradient(135deg, #eff6ff 0%, #f0f9ff 100%);
  border-bottom: 1.5px solid #bfdbfe;
}

.menu-title {
  flex: 1;
  font-size: 14px;
  font-weight: 600;
  color: #374151;
}

.expand-icon {
  width: 16px;
  height: 16px;
  transition: transform 0.3s cubic-bezier(0.4, 0, 0.2, 1);
  opacity: 0.7;
  color: #6b7280;
}

.menu-header.expanded .expand-icon {
  transform: rotate(90deg);
  color: #4f46e5;
}

.submenu {
  max-height: 0;
  overflow: hidden;
  transition: max-height 0.4s cubic-bezier(0.4, 0, 0.2, 1);
  background: linear-gradient(180deg, #f9fafb 0%, #ffffff 100%);
}

.submenu.expanded {
  /* 2026-09-27：原固定 300px，动态插件装多了直接截断（显示不下）。
     放开到视口大头并允许组内滚动兜底；再多时侧栏 .menu-tree-wrap 自身也可滚。 */
  max-height: min(72vh, 1200px);
  overflow-y: auto;
  overflow-x: hidden;
}
.submenu.expanded::-webkit-scrollbar { width: 6px; }
.submenu.expanded::-webkit-scrollbar-thumb { background: #c3ccd9; border-radius: 3px; }
html[data-tss-base='dark'] .submenu.expanded::-webkit-scrollbar-thumb { background: #24314d; }

.submenu-item {
  padding: 6px 16px 6px 42px; /* 减少垂直padding */
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  transition: all 0.2s ease;
  position: relative;
  border-left: 3px solid transparent;
  border-bottom: 1px solid transparent;
}

.submenu-item:not(:last-child) {
  border-bottom-color: #f3f4f6;
}

.submenu-item:hover {
  background: linear-gradient(135deg, #f8fafc 0%, #f1f5f9 100%);
  padding-left: 46px;
  border-left-color: #d1d5db;
  border-bottom-color: #e5e7eb;
}

.submenu-item.active {
  background: linear-gradient(135deg, #eff6ff 0%, #dbeafe 100%);
  border-left-color: #4f46e5;
  color: #1e40af;
  border-bottom-color: #bfdbfe;
}

.submenu-item.active .submenu-text {
  color: #1e40af;
  font-weight: 600;
}

.submenu-item::before {
  content: '';
  position: absolute;
  left: 26px;
  top: 50%;
  width: 5px;
  height: 5px;
  background: #9ca3af;
  border-radius: 50%;
  transform: translateY(-50%);
  transition: all 0.2s ease;
  border: 1px solid #e5e7eb;
}

.submenu-item:hover::before {
  background: #4f46e5;
  width: 7px;
  height: 7px;
  border-color: #4f46e5;
  box-shadow: 0 0 0 2px rgba(79, 70, 229, 0.2);
}

.submenu-item.active::before {
  background: #1e40af;
  width: 7px;
  height: 7px;
  border-color: #1e40af;
  box-shadow: 0 0 0 2px rgba(30, 64, 175, 0.2);
}

.submenu-text {
  font-size: 13px;
  color: #4b5563;
  transition: all 0.2s ease;
}

/* 图标占位符样式 - 紧凑版 */
.icon-placeholder {
  width: 20px;
  height: 20px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: white;
  font-size: 11px;
  font-weight: 700;
  position: relative;
  overflow: hidden;
  border: 1px solid rgba(255, 255, 255, 0.2);
  flex-shrink: 0; /* 防止图标被压缩 */
}

/* 主标题图标 */
.sidebar-header .icon-placeholder {
  background: linear-gradient(135deg, #4f46e5, #3730a3);
  box-shadow: 0 3px 10px rgba(79, 70, 229, 0.3);
  border-color: rgba(255, 255, 255, 0.3);
}

/* 文件夹图标 */
.icon-placeholder.folder {
  background: linear-gradient(135deg, #06b6d4, #0891b2);
  box-shadow: 0 2px 8px rgba(6, 182, 212, 0.25);
  border-color: rgba(255, 255, 255, 0.3);
}

/* 功能图标 */
.icon-placeholder.func {
  background: linear-gradient(135deg, #10b981, #059669);
  box-shadow: 0 2px 6px rgba(16, 185, 129, 0.25);
  border-color: rgba(255, 255, 255, 0.3);
}

/* 特殊功能图标变化 */
.submenu-item:nth-child(2n) .icon-placeholder.func {
  background: linear-gradient(135deg, #8b5cf6, #7c3aed);
  box-shadow: 0 2px 6px rgba(139, 92, 246, 0.25);
}

.submenu-item:nth-child(3n) .icon-placeholder.func {
  background: linear-gradient(135deg, #f59e0b, #d97706);
  box-shadow: 0 2px 6px rgba(245, 158, 11, 0.25);
}

.submenu-item:nth-child(4n) .icon-placeholder.func {
  background: linear-gradient(135deg, #ef4444, #dc2626);
  box-shadow: 0 2px 6px rgba(239, 68, 68, 0.25);
}

.submenu-item:nth-child(5n) .icon-placeholder.func {
  background: linear-gradient(135deg, #ec4899, #be185d);
  box-shadow: 0 2px 6px rgba(236, 72, 153, 0.25);
}

/* 图标悬停效果 */
.icon-placeholder::before {
  content: '';
  position: absolute;
  top: -50%;
  left: -50%;
  width: 200%;
  height: 200%;
  background: linear-gradient(45deg, transparent, rgba(255, 255, 255, 0.4), transparent);
  transform: rotate(45deg);
  transition: all 0.6s;
  opacity: 0;
}

.submenu-item:hover .icon-placeholder::before,
.menu-header:hover .icon-placeholder::before {
  animation: shine 0.6s ease-in-out;
}

/* 扫描结果项样式（新增，类似编辑任务） */
.scan-result-item {
  position: relative;
  padding-right: 36px !important;
  padding-left: 56px !important; /* 更深的缩进 */
}

/* 结果来源胶囊（2026-09-23）
   由来：动态结果节点原先一律用 20×20 的字母方块（S/C），用户分不清「扫描结果」与
   「代码审计结果」，AI 渗透历史的节点更是没有。改为文字胶囊后一眼可辨。
   三类配色沿用原图标语义：扫描=绿、代码审计=紫、AI=橙（原图标被 nth-child 循环改色，
   故这里一律用显式类名固定色，不再受行号影响）。 */
.node-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 30px;
  height: 16px;
  padding: 0 7px;
  border-radius: 999px;
  color: #ffffff;
  font-size: 10px;
  font-weight: 700;
  line-height: 1;
  letter-spacing: 0.3px;
  white-space: nowrap;
  flex-shrink: 0;
  border: 1px solid rgba(255, 255, 255, 0.25);
}

.node-badge-scan {
  background: linear-gradient(135deg, #10b981, #059669);
  box-shadow: 0 2px 6px rgba(16, 185, 129, 0.28);
}

.node-badge-ca {
  background: linear-gradient(135deg, #8b5cf6, #7c3aed);
  box-shadow: 0 2px 6px rgba(139, 92, 246, 0.28);
}

/* 主机资产（2026-10-24）：青蓝系 —— 与扫描(绿)/审计(紫)/AI(橙)/爆破(玫红)/编辑(蓝)六色区分 */
.node-badge-host {
  background: linear-gradient(135deg, #06b6d4, #0891b2);
  box-shadow: 0 2px 6px rgba(6, 182, 212, 0.28);
}

.node-badge-ai {
  background: linear-gradient(135deg, #f59e0b, #d97706);
  box-shadow: 0 2px 6px rgba(245, 158, 11, 0.28);
}

/* 动态爆破列表（3.538）：玫红系 —— 与扫描/审计/AI 四色区分 */
.node-badge-brute {
  background: linear-gradient(135deg, #f43f5e, #e11d48);
  box-shadow: 0 2px 6px rgba(244, 63, 94, 0.28);
}

/* 正在编辑的任务（2026-10-14）：蓝色系 —— 与扫描(绿)/审计(紫)/AI(橙)/爆破(玫红)四色区分。
   语义是"可编辑/编辑中"，不沿用结果来源语义，故单列一色。 */
.node-badge-edit {
  background: linear-gradient(135deg, #3b82f6, #2563eb);
  box-shadow: 0 2px 6px rgba(59, 130, 246, 0.28);
}

/* 任务详情（2026-12-16）：灰紫系 —— 与既有六色区分 */
.node-badge-detail {
  background: linear-gradient(135deg, #8b5cf6, #7c3aed);
  box-shadow: 0 2px 6px rgba(139, 92, 246, 0.28);
}

/* 激活态提高对比度（与 .submenu-item.active 的浅蓝底协调） */
.scan-result-item.active .node-badge,
.editing-task-item.active .node-badge {
  border-color: rgba(255, 255, 255, 0.5);
}

.scan-result-name {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  margin-right: 8px;
}

/* 关闭扫描结果按钮 */
.close-scan-btn {
  position: absolute;
  right: 8px;
  top: 50%;
  transform: translateY(-50%);
  width: 20px;
  height: 20px;
  border: none;
  border-radius: 6px;
  background: linear-gradient(135deg, #dbeafe, #bfdbfe);
  color: #1e40af;
  font-size: 16px;
  font-weight: 600;
  line-height: 1;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.2s cubic-bezier(0.4, 0, 0.2, 1);
  box-shadow: 0 1px 3px rgba(30, 64, 175, 0.15);
  opacity: 0;
  z-index: 10;
}

.scan-result-item:hover .close-scan-btn {
  opacity: 1;
}

.close-scan-btn:hover {
  background: linear-gradient(135deg, #3b82f6, #2563eb);
  color: #ffffff;
  transform: translateY(-50%) scale(1.15);
  box-shadow: 0 3px 8px rgba(30, 64, 175, 0.35);
}

.close-scan-btn:active {
  transform: translateY(-50%) scale(0.95);
}

.scan-result-item.active .close-scan-btn {
  background: linear-gradient(135deg, #bfdbfe, #93c5fd);
  color: #1e3a8a;
  opacity: 0.9;
}

@keyframes shine {
  0% {
    transform: translateX(-100%) translateY(-100%) rotate(45deg);
    opacity: 0;
  }
  50% {
    opacity: 1;
  }
  100% {
    transform: translateX(100%) translateY(100%) rotate(45deg);
    opacity: 0;
  }
}

/* 动画效果 */
@keyframes slideInLeft {
  from {
    opacity: 0;
    transform: translateX(-20px);
  }
  to {
    opacity: 1;
    transform: translateX(0);
  }
}

.menu-section {
  animation: slideInLeft 0.4s ease forwards;
}

.menu-section:nth-child(2) { animation-delay: 0.08s; }
.menu-section:nth-child(3) { animation-delay: 0.16s; }
.menu-section:nth-child(4) { animation-delay: 0.24s; }
.menu-section:nth-child(5) { animation-delay: 0.32s; }
.menu-section:nth-child(6) { animation-delay: 0.40s; }

/* 滚动条样式 */
.sidebar-container::-webkit-scrollbar {
  width: 6px; /* 减小滚动条宽度 */
}

.sidebar-container::-webkit-scrollbar-track {
  background: #f8fafc;
  border-radius: 3px;
  border: 1px solid #e5e7eb;
}

.sidebar-container::-webkit-scrollbar-thumb {
  background: linear-gradient(180deg, #cbd5e1, #94a3b8);
  border-radius: 3px;
  border: 1px solid #e5e7eb;
}

.sidebar-container::-webkit-scrollbar-thumb:hover {
  background: linear-gradient(180deg, #94a3b8, #64748b);
  border-color: #d1d5db;
}


/* 编辑任务项样式优化 */
.editing-task-item {
  position: relative;
  padding-right: 36px !important; /* 为关闭按钮留出空间 */
}

.editing-task-name {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  margin-right: 8px;
}

/* 关闭按钮 - 精美设计 */
.close-edit-btn {
  position: absolute;
  right: 8px;
  top: 50%;
  transform: translateY(-50%);
  width: 20px;
  height: 20px;
  border: none;
  border-radius: 6px;
  background: linear-gradient(135deg, #fee2e2, #fecaca);
  color: #dc2626;
  font-size: 16px;
  font-weight: 600;
  line-height: 1;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.2s cubic-bezier(0.4, 0, 0.2, 1);
  box-shadow: 0 1px 3px rgba(220, 38, 38, 0.15);
  opacity: 0;
  z-index: 10;
}

/* 鼠标悬停在任务项上时显示关闭按钮 */
.editing-task-item:hover .close-edit-btn {
  opacity: 1;
}

/* 关闭按钮悬停效果 */
.close-edit-btn:hover {
  background: linear-gradient(135deg, #ef4444, #dc2626);
  color: #ffffff;
  transform: translateY(-50%) scale(1.15);
  box-shadow: 0 3px 8px rgba(220, 38, 38, 0.35);
}

/* 关闭按钮按下效果 */
.close-edit-btn:active {
  transform: translateY(-50%) scale(0.95);
  box-shadow: 0 1px 4px rgba(220, 38, 38, 0.3);
}

/* 关闭按钮聚焦效果（键盘导航） */
.close-edit-btn:focus {
  outline: none;
  box-shadow: 0 0 0 3px rgba(220, 38, 38, 0.2);
}

/* 为激活状态的编辑任务项调整关闭按钮样式 */
.editing-task-item.active .close-edit-btn {
  background: linear-gradient(135deg, #fecaca, #fca5a5);
  color: #991b1b;
  opacity: 0.9;
}

.editing-task-item.active:hover .close-edit-btn {
  opacity: 1;
}

.editing-task-item.active .close-edit-btn:hover {
  background: linear-gradient(135deg, #ef4444, #dc2626);
  color: #ffffff;
}

/* 响应式设计 */
@media (max-width: 768px) {
  .sidebar-container {
    width: 280px;
    padding: 12px 8px 0 8px;
  }

  .sidebar-header-text {
    font-size: 15px;
  }

  .submenu-item {
    padding: 5px 12px 5px 36px;
  }
}
</style>
