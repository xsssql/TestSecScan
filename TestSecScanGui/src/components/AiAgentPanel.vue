<!--
  /src/components/AiAgentPanel.vue
  AI 渗透代理面板（2026-08-28 新增）—— 控制器透传的事件流式展示 + 危险动作人工确认
  挂载于 App.vue 的 tab=16（其他面板占 0~15，插件 18+，5000=反连平台聚合页，7000+=任务聚焦副本）。
  **任务聚焦副本（2026-09-23）**：任务列表右键「查看 AI 渗透历史」不再弹模态框，而是打开一条
  7000+ 动态页签，页签里是本组件的副本并传入 `focusTaskIde` —— 历史任务列表按该扫描任务过滤、
  自动落在「历史任务」子页签并选中该任务最近一条会话。副本与主面板**共用同一份全局任务列表**
  （GetAiTaskList 不按任务过滤：回包没有请求关联字段，多实例各发一份必然互相覆盖），
  过滤在本地做；同时副本必须屏蔽"全局副作用"（window 事件监听、未签名外部工具告警、
  非本人发起的操作回执弹窗），否则一次右键会重复下发 AI 任务 / 每开一个副本都弹一次告警。
  设计：
    左侧 = 任务历史列表（Status 徽标 + 目标漏洞 + 触发时间）
    右侧 = 当前任务的"过程事件流"（thought/action/observation/screenshot/confirm_request）
    顶栏 = 在线 AiAgent 下拉 + AI 设置按钮 + 任务详情（执行中弹"停止"）
  协议通道：GetAiTaskList / GetAiTaskListResult / GetAiTaskDetail / GetAiTaskDetailResult /
    GetAiAgentConfig / GetAiAgentConfigResult / SaveAiAgentConfig / AiAnalyzeVuln / AiTaskError /
    AiAgentProgress / AiAgentResult / AiAgentConfirm / AiStopTask
-->
<template>
  <div class="ai-agent-panel" ref="panelEl">
    <!-- ===== 顶栏 ===== -->
    <div class="ai-topbar">
      <div class="ai-topbar-left">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>
        </svg>
        <span class="ai-title">{{ $t('AiAgent.Page.Title') }}</span>
        <span class="ai-status-dot" :class="{ online: hasAgent }"></span>
        <span class="ai-status-text">{{ hasAgent ? $t('AiAgent.Alert.AgentsOnline', { n: onlineAgents.length }) : $t('AiAgent.Page.NoAgent') }}</span>
      </div>
      <div class="ai-topbar-right">
        <select v-model="selectedAgent" class="ai-select">
          <option value="">{{ $t('AiAgent.Page.AutoSelectAgent') }}</option>
          <option v-for="a in onlineAgents" :key="a.NodeUUID" :value="a.NodeUUID">
            {{ a.NodeName }}（{{ a.Hostname || a.NodeIP }}）
          </option>
        </select>
        <button class="ai-btn ai-btn-secondary" @click="loadConfig">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>
          {{ $t('common.refresh') }}
        </button>
      </div>
    </div>

    <!-- ===== 子导航 tab（2026-09-01 四 tab 重构，样式同全局Hook配置 hook-sub-nav-tab）===== -->
    <nav class="ai-sub-nav">
      <button
          class="ai-sub-nav-tab"
          :class="{ 'ai-tab-active': activeTab === 'settings' }"
          @click="activeTab = 'settings'"
      >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>
        <span class="ai-tab-label" :title="$t('GuiHtml.Tree.Settings')">{{ $t('GuiHtml.Tree.Settings') }}</span>
      </button>
      <button
          class="ai-sub-nav-tab"
          :class="{ 'ai-tab-active': activeTab === 'tasks' }"
          @click="activeTab = 'tasks'"
      >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/></svg>
        <span class="ai-tab-label" :title="$t('AiAgent.Page.HistoryTasks')">{{ $t('AiAgent.Page.HistoryTasks') }}</span>
      </button>
      <button
          class="ai-sub-nav-tab"
          :class="{ 'ai-tab-active': activeTab === 'prompts' }"
          @click="activeTab = 'prompts'"
      >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>
        <span class="ai-tab-label" :title="$t('AiAgent.Page.PromptGroupConfig')">{{ $t('AiAgent.Page.PromptGroupConfig') }}</span>
      </button>
      <button
          class="ai-sub-nav-tab"
          :class="{ 'ai-tab-active': activeTab === 'skills' }"
          @click="activeTab = 'skills'"
      >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/></svg>
        <span class="ai-tab-label" :title="$t('AiAgent.Page.SkillLibConfig')">{{ $t('AiAgent.Page.SkillLibConfig') }}</span>
      </button>
    <!-- ===== 安全加固 tab（2026-12-19）：加固与运维开关，随 AiConfig 下发到所有在线 AiAgent ===== -->
    <button
        class="ai-sub-nav-tab"
        :class="{ 'ai-tab-active': activeTab === 'hardening' }"
        @click="activeTab = 'hardening'"
    >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
        <span class="ai-tab-label" :title="$t('AiAgent.Page.Hardening')">{{ $t('AiAgent.Page.Hardening') }}</span>
    </button>
    <!-- ===== 范围申请 tab（2026-12-20）：network_access 的申请在这里批准 / 拒绝 ===== -->
    <button
        class="ai-sub-nav-tab"
        :class="{ 'ai-tab-active': activeTab === 'scopeRequests' }"
        @click="activeTab = 'scopeRequests'"
    >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><path d="M2 12h20M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
        <span class="ai-tab-label" :title="$t('AiAgent.Page.ScopeRequests')">{{ $t('AiAgent.Page.ScopeRequests') }}</span>
    </button>
    <!-- ===== 流量监控 tab（2027-01-02）：AI 会话发出的全部请求流水（审计开关默认关），被拦截的请求在「范围申请」里审批 ===== -->
    <button
        class="ai-sub-nav-tab"
        :class="{ 'ai-tab-active': activeTab === 'traffic' }"
        @click="activeTab = 'traffic'"
    >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/></svg>
        <span class="ai-tab-label" :title="$t('AiAgent.Page.TrafficMonitor')">{{ $t('AiAgent.Page.TrafficMonitor') }}</span>
    </button>
    <!-- ===== 通知配置 tab（2026-12-20）：AI 发现通知的通道 / 过滤 / 发送测试 ===== -->
    <button
        class="ai-sub-nav-tab"
        :class="{ 'ai-tab-active': activeTab === 'notify' }"
        @click="activeTab = 'notify'"
    >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/><path d="M13.73 21a2 2 0 0 1-3.46 0"/></svg>
        <span class="ai-tab-label" :title="$t('AiAgent.Page.Notify')">{{ $t('AiAgent.Page.Notify') }}</span>
    </button>

      <button
          class="ai-sub-nav-tab"
          :class="{ 'ai-tab-active': activeTab === 'tools' }"
          @click="activeTab = 'tools'"
      >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg>
        <span class="ai-tab-label" :title="$t('AiAgent.Page.BuiltinTools')">{{ $t('AiAgent.Page.BuiltinTools') }}</span>
      </button>
      <!-- 外部工具调用（2026-09-19）：紧邻「内置工具」右侧的独立 tab -->
      <button
          class="ai-sub-nav-tab"
          :class="{ 'ai-tab-active': activeTab === 'extTools' }"
          @click="activeTab = 'extTools'"
      >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2v6m0 8v6M2 12h6m8 0h6"/><circle cx="12" cy="12" r="3"/></svg>
        <span class="ai-tab-label" :title="$t('AiAgent.ExtTool.Title')">{{ $t('AiAgent.ExtTool.Title') }}</span>
      </button>
      <!-- 2026-09-05 移除 双进度条/场景结果/报告查看/禁止技能 四个 tab：
           报告已并入历史任务事件流右侧视图；禁止技能改为提示词组「禁止技能」+ AiAgent 内置基线拦截 -->
      <button
          class="ai-sub-nav-tab"
          :class="{ 'ai-tab-active': activeTab === 'workflowLog' }"
          @click="activeTab = 'workflowLog'"
      >
        <svg class="ai-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/></svg>
        <span class="ai-tab-label" :title="$t('ai.tabs.workflowLog')">{{ $t('ai.tabs.workflowLog') }}</span>
      </button>
    </nav>

    <!-- ===== 设置 tab：内嵌 AI 设置表单（2026-09-01 由弹窗改为 tab） ===== -->
    <AiAgentSettings
        v-if="activeTab === 'settings'"
        inline
        :visible="true"
        :config="aiConfig"
        :online-count="onlineAgents.length"
        @onConfigSaved="handleConfigSaved"
    />

    <!-- ===== 提示词组配置 tab ===== -->
    <PromptGroupTab v-else-if="activeTab === 'prompts'" />

    <!-- ===== 技能库配置 tab ===== -->
    <SkillLibTab v-else-if="activeTab === 'skills'" />
    <HardeningTab v-else-if="activeTab === 'hardening'" :online-count="onlineAgents.length" />
    <ScopeRequestTab v-else-if="activeTab === 'scopeRequests'" />
    <TrafficMonitorTab v-else-if="activeTab === 'traffic'" />
    <NotifyTab v-else-if="activeTab === 'notify'" />

    <!-- ===== 内置工具 tab（2026-09-01 新增）：展示 Agent 注册的工具集 =====
         只展示**随二进制发布**的内置工具；用户自建的外部工具在同级右侧的
         「外部工具调用」tab（2026-09-19）里独立展示与下发。 -->
    <div v-else-if="activeTab === 'tools'" class="ai-tools-panel">
      <div class="ai-tools-header">
        <span>{{ $t('AiAgent.Tool.NamePermission') }}</span>
        <span>{{ $t('common.description') }}</span>
        <span>{{ $t('AiAgent.Tool.ExampleArgs') }}</span>
      </div>
      <div class="ai-tools-body">
        <div v-for="tool in builtinAgentTools" :key="tool.name" class="ai-tool-card">
          <div class="ai-tool-name">
            <span>{{ tool.name }}</span>
            <span
              v-if="(tool as any).perm !== undefined"
              class="ai-tool-perm"
              :class="permClass((tool as any).perm)"
            >P{{ (tool as any).perm }} {{ permText((tool as any).perm) }}</span>
          </div>
          <div class="ai-tool-desc">{{ toolDescText(tool) }}</div>
          <div v-if="toolExampleText(tool)" class="ai-tool-example">
            <code>{{ toolExampleText(tool) }}</code>
          </div>
          <div v-else class="ai-tool-example ai-tool-example-none">{{ $t('AiAgent.Tool.NoExample') }}</div>
        </div>
        <div v-if="!builtinAgentTools.length" class="ai-tools-empty">
          {{ $t('AiAgent.Empty.NoToolInfo') }}
        </div>
      </div>
    </div>

    <!-- ===== 外部工具调用 tab（2026-09-19）：位于「内置工具」右侧 =====
         用户经 GUI 下发、控制器签名通过后才可被 AI 调用的扩展技能；
         未签名/被篡改的工具只在这里露出（不加载、AI 调不到）。 -->
    <ExternalToolPanel
        v-else-if="activeTab === 'extTools'"
        ref="extToolPanelRef"
        :agent-names="agentNameMap"
    />

    <template v-else-if="activeTab === 'workflowLog'">
      <!-- 工作流思维导图（2026-09-16 重做）：由**已有事件流**自动梳理成思维导图，
           支持缩放/平移；随历史任务里选中的会话切换。旧版 WorkflowLogViewer 依赖一个
           从未被填充的数据源，页签恒为空白，故替换。
           2026-09-17：选中「任务/漏洞」等**上级节点**时改为多工作流合并视图
           （该节点下每条会话一个分支，见 buildScopeMindmap）。 -->
      <div v-if="currentSessionId || isParentScope" class="ai-new-tab-content ai-workflow-mind">
        <WorkflowMindmap
          :events="events"
          :task="currentTask"
          :ai-config="aiConfig"
          :scope-groups="isParentScope ? scopeWorkflows : null"
          :scope-title="isParentScope ? (flowScope?.title || '') : ''"
          :scope-loading="isParentScope ? scopeLoading : null"
        />
        <!-- 上级节点作用域提示（2026-09-17）：说清"现在看的是节点下全部工作流"，
             并给出空态/超限说明（批量拉取单条超时按"无事件"降级，不阻塞整体） -->
        <div v-if="isParentScope" class="ai-flow-scope-bar">
          <span class="ai-flow-scope-text">
            {{ $t('AiAgent.Scope.ParentSelected', { title: flowScope?.title, n: scopeSessionTotal }) }}<template v-if="scopeSessionTotal > scopeSessions.length">{{ $t('AiAgent.Scope.LimitNote', { limit: scopeSessionLimit, shown: scopeSessions.length }) }}</template>{{ $t('AiAgent.Scope.ClickSessionHint') }}
          </span>
          <button class="ai-btn-mini" :disabled="!!(scopeLoading && scopeLoading.total > scopeLoading.done)" @click="loadScopeWorkflows()">
            {{ scopeLoading && scopeLoading.total > scopeLoading.done ? $t('common.loadingDots') : $t('AiAgent.Page.Reload') }}
          </button>
        </div>
      </div>
      <div v-else class="ai-empty-state">
        <!-- 2026-11-10：移除「时间窗口配置」面板（TimeWindowConfig）——
             其保存接口 /api/ai/saveTimeWindowConfig 后端从未实现（保存恒失败），配置不生效；
             真实的时间窗（任务拉取调度）是控制器 ai.taskPull.* 配置，不在此处。 -->
        {{ $t('AiAgent.Empty.WorkflowNoSession') }}
      </div>
    </template>

    <template v-else>
    <!-- ===== 节点状态条（2026-09-10 折叠改造：▸/▾ 三角形 展开/收起，同任务历史分组样式；顶栏「节点(N)」按钮已移除）===== -->
    <div v-if="onlineAgents.length" class="ai-node-bar">
      <div class="ai-node-bar-head" @click="nodeBarVisible = !nodeBarVisible">
        <span class="ai-node-bar-chevron" :class="{ open: nodeBarVisible }">▸</span>
        <span class="ai-node-bar-title">在线节点（{{ onlineAgents.length }}）</span>
        <span v-if="!nodeBarVisible" class="ai-node-bar-summary">{{ onlineAgents.filter(a => a.NodeStatus !== 'offline').length }} 个在线</span>
      </div>
      <div v-show="nodeBarVisible" class="ai-node-bar-cards">
        <div
          v-for="a in onlineAgents"
          :key="a.NodeUUID"
          class="ai-node-card"
          :class="{ offline: a.NodeStatus === 'offline', full: isNodeFull(a), selected: selectedNodeFilter === a.NodeUUID }"
          @click="toggleNodeFilter(a.NodeUUID)"
          @mouseenter="showNodeTip($event, a)"
          @mouseleave="hideNodeTip"
        >
          <div class="ai-node-card-head">
            <span class="ai-node-name">{{ a.NodeName || a.NodeUUID }}</span>
            <span class="ai-node-status" :class="'node-' + (a.NodeStatus || 'online')">
              {{ a.NodeStatus === 'offline' ? $t('AiAgent.Page.Offline') : $t('AiAgent.Page.Online') }}
            </span>
          </div>
          <div class="ai-node-card-meta">
            <div class="ai-node-metric">
              <span class="ai-metric-label">CPU</span>
              <div class="ai-metric-bar">
                <div class="ai-metric-fill" :style="barStyle(a.CpusPercent || 0, 100)" :class="loadClass(a.CpusPercent || 0)"></div>
              </div>
              <span class="ai-metric-val">{{ (a.CpusPercent || 0).toFixed(0) }}%</span>
            </div>
            <div class="ai-node-metric">
              <span class="ai-metric-label">{{ $t('common.memory') }}</span>
              <div class="ai-metric-bar">
                <div class="ai-metric-fill" :style="barStyle(a.MemPercent || 0, 100)" :class="loadClass(a.MemPercent || 0)"></div>
              </div>
              <span class="ai-metric-val">{{ (a.MemPercent || 0).toFixed(0) }}%</span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ===== 主体三栏：任务列表 + 会话流 + 报告 ===== -->
    <div class="ai-body" :style="{ gridTemplateColumns: taskListWidth + 'px 5px 1fr' }">
      <!-- 左侧：任务历史（2026-09-11 三层折叠：任务→漏洞→会话；宽度可拖拽调节） -->
      <div class="ai-task-list">
        <div class="ai-task-list-header">
          <span>{{ $t('AiAgent.Page.TaskHistory') }}</span>
          <div class="ai-task-list-tools">
            <!-- 多选模式（2026-12-20）：开启后每个会话前出现勾选框，可批量删除 -->
            <button class="ai-btn-mini ai-multi-toggle" :class="{ on: multiSelect }" :title="$t('AiAgent.Page.MultiSelect')" @click="toggleMultiSelect">☑</button>
            <button class="ai-btn-mini" @click="loadTaskList" :title="$t('common.refresh')">⟳</button>
          </div>
        </div>
        <div v-if="multiSelect" class="ai-multi-bar">
          <label class="ai-multi-all"><input type="checkbox" :checked="allSelected" @change="toggleSelectAll"> {{ $t('AiAgent.Page.SelectAll') }}</label>
          <span class="ai-multi-count">{{ $t('AiAgent.Page.SelectedCount', { n: selectedIds.size }) }}</span>
          <button class="ai-btn ai-btn-danger ai-multi-del" :disabled="!selectedIds.size" @click="deleteSelected">{{ $t('AiAgent.Page.DeleteSelected') }}</button>
        </div>
        <div class="ai-task-list-scroll" @contextmenu.prevent="openBlankMenu" @click.self="closeSessionMenu">
          <div v-for="g in taskGroups" :key="g.key" class="ai-task-group">
            <!-- 第一层：扫描任务（任务名称）；右键删除整组会话（2026-09-10）；
                 2026-09-11 每层左侧加彩色 SVG 图标（chevron 右侧），任务层=文件夹 -->
            <div class="ai-task-group-head" :class="{ open: expandedGroups.has(g.key), active: flowScope?.key === g.key }" @click="selectTaskGroup(g)" @contextmenu.prevent.stop="openGroupMenu($event, g)">
              <span class="ai-group-chevron">{{ expandedGroups.has(g.key) ? '▾' : '▸' }}</span>
              <svg class="ai-tree-icon icon-task" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>
              </svg>
              <div class="ai-group-head-main">
                <div class="ai-group-head-row">
                  <span class="ai-task-vuln" :title="g.taskName">{{ g.taskName }}</span>
                  <span class="ai-group-count">{{ g.count }} {{ $t('VulnDetail.Field.Session') }}</span>
                  <!-- 2026-09-17：点击上级节点即把"该节点下全部会话的工作流"设为作用域，
                       此处直接标出条数，用户才知道上面能看什么（工作流日志页签） -->
                  <span class="ai-flow-scope-hint" :class="{ on: flowScope?.key === g.key }"
                        :title="$t('AiAgent.Flow.ClickHintTask', { n: g.count })">
                    {{ flowScope?.key === g.key ? $t('AiAgent.Flow.SelectedCount', { n: g.count }) : $t('AiAgent.Flow.Count', { n: g.count }) }}
                  </span>
                  <span class="ai-task-status" :class="'status-' + g.latestStatus">{{ statusLabel(g.latestStatus) }}</span>
                  <button class="ai-merge-btn" :title="$t('AiAgent.Page.ViewMergedReport')" @click.stop="showMergedReport(g)">{{ $t('AiAgent.Page.MergeReport') }}</button>
                </div>
                <div class="ai-group-taskid">{{ $t('AiAgent.Page.ScanTask') }} {{ g.key.slice(0, 18) }}</div>
              </div>
            </div>
            <!-- 第二层：漏洞（漏洞名称），任务层展开后可见（2026-09-11 三层折叠）；漏洞层=盾牌警示 -->
            <div v-if="expandedGroups.has(g.key)" class="ai-task-group-body">
              <div v-for="vg in g.vulns" :key="vg.key" class="ai-vuln-group">
                <div class="ai-vuln-group-head" :class="{ open: expandedGroups.has(vg.key), active: flowScope?.key === vg.key }" @click="selectVulnGroup(g, vg)">
                  <span class="ai-group-chevron">{{ expandedGroups.has(vg.key) ? '▾' : '▸' }}</span>
                  <!-- 2026-09-13：漏洞层图标按**漏洞名称关键字**自动识别（sql/xss/rce/未授权/信息泄露/CVE…），
                       中英文关键字均可命中；图标内容取自 vulnIcon 工具表，配色见 .icon-vuln-* -->
                  <svg class="ai-tree-icon" :class="'icon-vuln-' + vulnIconKind(vg.vulnName)" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" v-html="vulnIconSvg(vg.vulnName)"></svg>
                  <span class="ai-task-vuln" :title="vg.vulnName">{{ vg.vulnName }}</span>
                  <span class="ai-group-count">{{ vg.count }}</span>
                  <span class="ai-flow-scope-hint" :class="{ on: flowScope?.key === vg.key }"
                        :title="$t('AiAgent.Flow.ClickHintVuln', { n: vg.count })">
                    {{ flowScope?.key === vg.key ? $t('AiAgent.Flow.SelectedCount', { n: vg.count }) : $t('AiAgent.Flow.Count', { n: vg.count }) }}
                  </span>
                  <span class="ai-task-status" :class="'status-' + vg.latestStatus">{{ statusLabel(vg.latestStatus) }}</span>
                </div>
                <!-- 第三层：会话（点击加载事件流；右键 重命名/删除）；会话层=聊天气泡 -->
                <div v-if="expandedGroups.has(vg.key)" class="ai-vuln-group-body">
                  <div
                    v-for="t in vg.tasks"
                    :key="t.SessionId"
                    class="ai-task-item"
                    :class="{ active: t.SessionId === currentSessionId }"
                    @click="selectTask(t)"
                    @contextmenu.prevent.stop="openSessionMenu($event, t)"
                  >
                    <!-- 2026-09-11 图标改左侧通栏列（24px 跨两行垂直居中）：标签(AI验证等)与状态行
                         全部位于图标右侧——此前图标只占第一行，第二行来源标签被压到图标正下方显得空；
                         行内容不变：第一行 状态+会话名+相对时间，第二行 来源标签+token -->
                    <!-- 多选勾选框（仅多选模式显示；阻止冒泡，避免勾选时切换当前会话） -->
                    <input v-if="multiSelect" type="checkbox" class="ai-task-check" :checked="selectedIds.has(t.SessionId)"
                      @click.stop @change="toggleSelect(t.SessionId)">
                    <div class="ai-task-item-left">
                      <!-- 会话图标按用途区分（2026-09-13）：渗透=准星 / 验证=盾牌勾选 / 审计=代码括号 / 其它=气泡 -->
                      <svg v-if="sessionIconKind(t) === 'pentest'" class="ai-tree-icon icon-pentest" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <circle cx="12" cy="12" r="9"/>
                        <circle cx="12" cy="12" r="3.2"/>
                        <line x1="12" y1="1.5" x2="12" y2="5"/>
                        <line x1="12" y1="19" x2="12" y2="22.5"/>
                        <line x1="1.5" y1="12" x2="5" y2="12"/>
                        <line x1="19" y1="12" x2="22.5" y2="12"/>
                      </svg>
                      <svg v-else-if="sessionIconKind(t) === 'verify'" class="ai-tree-icon icon-verify" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>
                        <polyline points="9 11.5 11.2 13.7 15.2 9.7"/>
                      </svg>
                      <svg v-else-if="sessionIconKind(t) === 'audit'" class="ai-tree-icon icon-audit" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <polyline points="16 18 22 12 16 6"/>
                        <polyline points="8 6 2 12 8 18"/>
                        <line x1="13.5" y1="5" x2="10.5" y2="19"/>
                      </svg>
                      <svg v-else class="ai-tree-icon icon-session" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <path d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5z"/>
                      </svg>
                    </div>
                    <div class="ai-task-item-main">
                      <div class="ai-task-item-row">
                        <span class="ai-task-status" :class="'status-' + (t.Status || 'running')">{{ statusLabel(t.Status) }}</span>
                        <span class="ai-task-name" :title="sessionName(t)">{{ sessionName(t) }}</span>
                        <span class="ai-task-time" :title="$t('AiAgent.Report.Created', { v: t.CreateTime })">{{ relTime(t.CreateTime) }}</span>
                      </div>
                      <div class="ai-task-item-row ai-task-item-sub">
                        <span v-if="triggerLabel(t.TriggerType)" class="ai-task-tag" :class="triggerClass(t.TriggerType)">{{ triggerLabel(t.TriggerType) }}</span>
                        <span v-if="t.TokenUsage" class="ai-task-token">🪙 {{ t.TokenUsage }}</span>
                      </div>
                      <div v-if="t.Conclusion" class="ai-task-conclusion">{{ truncate(t.Conclusion, 80) }}</div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
          <div v-if="!taskList.length" class="ai-empty">{{ $t('AiAgent.Page.NoTaskRecord') }}</div>
        </div>
      </div>

      <!-- 列宽拖拽条（2026-09-11）：任务历史 ↔ 会话过程 宽度调节；拖动范围 200~700px（相对 AI 面板容器计算，不受最左侧功能树影响） -->
      <div class="ai-resizer" @mousedown="startResize"><span class="ai-resizer-grip"></span></div>

      <!-- 右侧 AI 内容区（2026-09-10 重构：单列铺满窗口宽度，会话过程/任务报告 tab 切换） -->
      <div class="ai-main-top">
      <div class="ai-content">
        <div class="ai-stream-header">
          <div class="ai-content-tabs">
            <button class="ai-content-tab" :class="{ active: contentTab === 'stream' }" @click="contentTab = 'stream'">
              {{ $t('AiAgent.Page.SessionProcess') }}
            </button>
            <button class="ai-content-tab" :class="{ active: contentTab === 'report' }" @click="contentTab = 'report'">
              {{ $t('AiAgent.Page.TaskReport') }}<span v-if="currentTask && (currentTask.ReportMarkdown || currentTask.Conclusion)" class="ai-tab-badge"></span>
            </button>
          </div>
          <div class="ai-stream-actions">
            <span v-if="contentTab === 'stream' && currentTask" class="ai-stream-sub">{{ currentTask.VulnName || $t('common.task') }} #{{ currentSessionId?.slice(0, 12) }}</span>
            <!-- 支线提问（2026-12-20）：对运行中的会话问一句，代理用一次无工具补全作答，不打断主会话 -->
            <button v-if="contentTab === 'stream' && currentSessionId" class="ai-btn ai-sideq-toggle" :class="{ on: sideQOpen }" :title="$t('AiAgent.SideQ.Note')"
              @click="sideQOpen = !sideQOpen">{{ $t('AiAgent.SideQ.Title') }}</button>
            <button v-if="currentTask && (currentTask.Status === 'running' || currentTask.Status === 'queued')" class="ai-btn ai-btn-danger" @click="stopCurrent">
              {{ $t('common.stop') }}
            </button>
          </div>
        </div>
        <div v-if="sideQOpen && currentSessionId" class="ai-sideq">
          <div v-for="(qa, i) in sideQa" :key="i" class="ai-sideq-item" :class="{ 'is-error': qa.error }">
            <div class="ai-sideq-q">{{ qa.q }}</div>
            <div class="ai-sideq-a">{{ qa.a }}</div>
          </div>
          <div v-if="sideQBusy" class="ai-sideq-pending">{{ $t('AiAgent.SideQ.Waiting') }}</div>
          <div class="ai-sideq-input">
            <input v-model="sideQText" class="ai-sideq-text" maxlength="2000" :placeholder="$t('AiAgent.SideQ.Placeholder')"
              :disabled="sideQBusy" @keyup.enter="askSideQuestion" />
            <button class="ai-btn ai-btn-primary" :disabled="sideQBusy || !sideQText.trim()" @click="askSideQuestion">{{ $t('AiAgent.SideQ.Ask') }}</button>
          </div>
          <div class="ai-sideq-note">{{ $t('AiAgent.SideQ.Note') }}</div>
        </div>
        <!-- 任务级 AI 可观测性提示条（2026-09-12）：任务勾选 AI 渗透但任务级会话未启动/未完成扫描时明确告知 -->
        <div v-if="taskLevelHint" class="ai-tasklevel-notice" :class="taskLevelHint.kind === 'warn' ? 'is-warn' : 'is-info'">
          <span class="ai-tln-icon">{{ taskLevelHint.kind === 'warn' ? '⚠' : 'ℹ' }}</span>
          <span class="ai-tln-text">{{ taskLevelHint.text }}</span>
          <button class="ai-tln-close" :title="$t('AiAgent.Page.DismissHint')" @click="dismissTaskLevelHint">×</button>
        </div>
        <!-- 会话过程（事件流，铺满窗口宽度） -->
        <!-- 上级节点作用域提示（2026-09-17）：事件流是"一个会话一条流"，无法合并，
             故此处明确告知用户去哪里看该节点下的全部工作流，避免以为"只有这一条会话"。 -->
        <div v-if="isParentScope" class="ai-flow-scope-notice">
          {{ $t('AiAgent.Scope.Notice', { title: flowScope?.title, n: scopeSessions.length }) }}
        </div>
        <div class="ai-stream" ref="streamRef" v-show="contentTab === 'stream'">
          <div class="ai-stream-body" @scroll="onStreamScroll">
          <!-- 事件过多提示（上下文长度治理：仅渲染最近 N 条） -->
          <div v-if="truncatedCount > 0" class="ai-event-truncated">
            事件过多，仅显示最近 {{ MAX_RENDER_EVENTS }} 条（共 {{ events.length }} 条）
          </div>
          <template v-for="(item, idx) in renderEvents" :key="idx">
            <!-- 连续 observation 折叠行（点击展开） -->
            <div v-if="item.type === 'fold'" class="ai-event-fold" @click="toggleFold(item.index)">
              … {{ item.count }} 条中间 observation（点击展开）
            </div>
            <!-- 正常事件：**按来源侧左右分栏**（2026-09-17 用户要求"像聊天框一样"）：
                 AI 思考/操作/观察靠左；系统自动发送、人工干预靠右，并各自打来源徽标。
                 来源判定收在 aiEventOrigin.ts（纯函数 + 单测），模板不重复写 if/else。 -->
            <div v-else class="ai-event-row" :class="'evrow-' + item.origin.side">
              <div class="ai-event" :class="'ev-' + item.ev.Type">
              <div class="ai-event-head">
                <span class="ai-event-time">{{ (item.ev.CreateTime || '').slice(11, 19) }}</span>
                <span class="ai-event-origin" :class="'origin-' + item.origin.side" :title="item.origin.hint">{{ item.origin.label }}</span>
                <span class="ai-event-tag" :class="eventTagClass(item.ev)">
                  <svg class="ai-event-tag-ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path :d="eventIconOf(item.ev)"/></svg>
                  {{ eventTagOf(item.ev) }}
                </span>
                <!-- 工具名：action/observation 已在气泡内以胶囊展示，头部不再重复 -->
                <span v-if="item.ev.Tool && item.ev.Type !== 'action' && item.ev.Type !== 'observation'" class="ai-event-tool">{{ item.ev.Tool }}</span>
              </div>
              <div v-if="item.ev.Content || item.ev.Args" class="ai-event-content">
                <!-- 用户引导提示回显（2026-09-15 新增）：把"用户说过什么"渲染成用户气泡。
                     背景：此前用户发的引导语只在 GUI 侧清空输入框，事件流里完全没有痕迹——
                     发完消息界面上什么都不显示，用户只能怀疑消息没发出去（用户实测反馈）。
                     AiAgent 受理时回发 user_hint 事件，随历史落盘，回放同样可见。 -->
                <template v-if="item.ev.Type === 'user_hint'">
                  <div class="ai-user-bubble">{{ item.ev.Content }}</div>
                </template>
                <!-- 2026-09-10 思考气泡（对齐 zcode/codex）：完成后仅一行结果摘要入会话，
                     点击展开查看完整思考过程（链条视图），收起后回到结果气泡 -->
                <template v-else-if="item.ev.Type === 'thought'">
                  <div class="ai-thought-bubble" :class="{ expanded: isContentExpanded(item.index) }">
                    <template v-if="!isContentExpanded(item.index)">
                      <div class="ai-bubble-head" @click="toggleThought(item.index)">
                        <span class="ai-thought-bubble-tag">{{ $t('AiAgent.Page.DeepThinking') }}</span>
                        <span class="ai-thought-bubble-summary">{{ thoughtSummary(item.ev.Content) }}</span>
                        <span class="ai-tool-toggle">{{ $t('AiAgent.Page.Expand') }}</span>
                      </div>
                    </template>
                    <template v-else>
                      <div class="ai-bubble-head" @click="toggleThought(item.index)">
                        <span class="ai-thought-bubble-tag">{{ $t('AiAgent.Page.DeepThinkingProcess') }}</span>
                        <span class="ai-bubble-spacer"></span>
                        <button class="ai-bubble-copy" :title="$t('AiAgent.Page.CopyReasoning')" @click.stop="copyBubble(item.ev.Content)">
                          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
                          {{ $t('common.copy') }}
                        </button>
                        <span class="ai-tool-toggle" @click="toggleThought(item.index)">{{ $t('AiAgent.Page.Collapse') }}</span>
                      </div>
                      <div class="ai-thought-chain" @click.stop>{{ item.ev.Content }}</div>
                    </template>
                  </div>
                </template>
                <!-- 2026-09-11 调用工具气泡：SVG 工具图标 +「调用工具」+ 工具名胶囊 + 实际调用内容；
                     2026-09-12：仅头部（.ai-tool-head）可折叠，内容区可选可复制，展开态头部提供「复制」按钮 -->
                <template v-else-if="item.ev.Type === 'action'">
                  <div class="ai-tool-bubble"
                       :class="{ expanded: isContentExpanded(item.index), 'from-audit-poc': isAuditPocAction(item.ev) }">
                    <div class="ai-tool-head" @click="toggleThought(item.index)">
                      <span class="ai-tool-ico" :class="'tool-ico-' + toolIconKind(item.ev.Tool)">
                        <svg v-if="toolIconKind(item.ev.Tool) === 'http'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
                        <svg v-else-if="toolIconKind(item.ev.Tool) === 'browser'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><line x1="3" y1="9" x2="21" y2="9"/><circle cx="6" cy="6.5" r="0.5" fill="currentColor"/><circle cx="8.5" cy="6.5" r="0.5" fill="currentColor"/></svg>
                        <svg v-else-if="toolIconKind(item.ev.Tool) === 'code'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>
                        <svg v-else-if="toolIconKind(item.ev.Tool) === 'finish'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 15s1-1 4-1 5 2 8 2 4-1 4-1V3s-1 1-4 1-5-2-8-2-4 1-4 1z"/><line x1="4" y1="22" x2="4" y2="15"/></svg>
                        <svg v-else-if="toolIconKind(item.ev.Tool) === 'search'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
                        <svg v-else-if="toolIconKind(item.ev.Tool) === 'oob'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>
                        <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg>
                      </span>
                      <!-- 标签按**动作来源**区分（2026-09-16）：审计自动构建 POC 的动作不是
                           模型选的工具，应与普通工具调用在视觉上区分开（用户要求）。
                           判断收在 actionLabelOf 纯函数里（带单测）。 -->
                      <span class="ai-tool-call">{{ actionLabelOf(item.ev) }}</span>
                      <span class="ai-tool-name-capsule">{{ item.ev.Tool }}</span>
                      <span v-if="item.ev.Url" class="ai-tool-url">{{ shortUrl(item.ev.Url) }}</span>
                      <span v-if="!isContentExpanded(item.index)" class="ai-tool-arg-preview">{{ argPreviewText(item.ev) }}</span>
                      <button v-if="isContentExpanded(item.index)" class="ai-bubble-copy" :title="$t('AiAgent.Page.CopyToolArgs')" @click.stop="copyBubble(actionText(item.ev))">
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
                        {{ $t('common.copy') }}
                      </button>
                      <span class="ai-tool-toggle">{{ isContentExpanded(item.index) ? $t('AiAgent.Page.Collapse') : $t('AiAgent.Page.Expand') }}</span>
                    </div>
                    <div v-if="isContentExpanded(item.index)" class="ai-tool-args" @click.stop>{{ chainText(actionText(item.ev)) }}</div>
                  </div>
                </template>
                <!-- 2026-09-11 观察气泡：带边框，2026-09-12 起仅头部（.ai-obs-head）可折叠；
                     内容区可选中复制、展开态头部提供「复制」按钮（几千行响应展开为可滚动链条视图） -->
                <template v-else-if="item.ev.Type === 'observation'">
                  <div class="ai-obs-bubble" :class="{ expanded: isContentExpanded(item.index) }">
                    <div class="ai-obs-head" @click="toggleThought(item.index)">
                      <svg class="ai-obs-ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
                      <span class="ai-obs-tag">{{ $t('AiAgent.Page.Observation') }}</span>
                      <span v-if="item.ev.Tool" class="ai-tool-name-capsule obs">{{ item.ev.Tool }}</span>
                      <span v-if="!isContentExpanded(item.index)" class="ai-obs-summary">{{ firstLine(item.ev.Content) }}</span>
                      <span class="ai-obs-meta">{{ contentMeta(item.ev.Content) }}</span>
                      <button v-if="isContentExpanded(item.index)" class="ai-bubble-copy" :title="$t('AiAgent.Page.CopyObservation')" @click.stop="copyBubble(item.ev.Content)">
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
                        {{ $t('common.copy') }}
                      </button>
                      <span class="ai-tool-toggle">{{ isContentExpanded(item.index) ? $t('AiAgent.Page.Collapse') : $t('AiAgent.Page.Expand') }}</span>
                    </div>
                    <div v-if="isContentExpanded(item.index)" class="ai-obs-chain" @click.stop>{{ chainText(item.ev.Content) }}</div>
                  </div>
                </template>
                <!-- 2026-09-10 通用折叠：大内容（提示/错误等）默认一行摘要，
                     展开为可滚动链条视图（65536 字封顶），避免千行响应直接刷屏 -->
                <template v-else-if="isFoldable(item.ev) && !isContentExpanded(item.index)">
                  <div class="ai-ev-collapsed" @click="expandContent(item.index)">
                    <span class="ai-ev-summary">{{ firstLine(item.ev.Content) }}</span>
                    <span class="ai-ev-meta">{{ contentMeta(item.ev.Content) }}</span>
                    <span class="ai-event-expand">{{ $t('AiAgent.Page.Expand') }}</span>
                  </div>
                </template>
                <template v-else-if="isFoldable(item.ev)">
                  <div class="ai-event-chain" @click.stop>{{ chainText(item.ev.Content) }}</div>
                  <div class="ai-event-chain-actions">
                    <button class="ai-bubble-copy" :title="$t('AiAgent.Page.CopyContent')" @click.stop="copyBubble(item.ev.Content)">
                      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
                      {{ $t('common.copy') }}
                    </button>
                    <span class="ai-event-expand" @click="collapseContent(item.index)">{{ $t('AiAgent.Page.Collapse') }}</span>
                  </div>
                </template>
                <div v-else class="ai-event-plain">{{ item.ev.Content }}</div>
              </div>
              <div v-if="item.ev.Url" class="ai-event-url">→ {{ item.ev.Url }}</div>
              <!-- 截图懒加载：默认缩略图，点击放大 -->
              <img
                v-if="item.ev.ScreenshotBase64"
                :src="'data:image/jpeg;base64,' + item.ev.ScreenshotBase64"
                class="ai-event-shot"
                :class="{ 'shot-thumb': !isShotExpanded(item.index) }"
                :title="isShotExpanded(item.index) ? $t('AiAgent.Page.ClickToShrink') : $t('AiAgent.Page.ClickToEnlarge')"
                @click="toggleShot(item.index)"
              />
              </div>
            </div>
          </template>
          <!-- 2026-09-10 思考中（同行快速打字）：默认单行滚动打印，点击展开为链条视图 -->
          <div v-if="liveDelta.sessionId === currentSessionId && liveDelta.text" class="ai-live-thought" :class="{ expanded: liveExpanded }" @click="liveExpanded = !liveExpanded" :title="liveExpanded ? $t('AiAgent.Page.CollapseProcess') : $t('AiAgent.Page.ExpandReasoning')">
            <template v-if="!liveExpanded">
              <span class="ai-live-tag">{{ $t('AiAgent.Page.LiveReasoning') }}</span>
              <span class="ai-live-temp">{{ $t('AiAgent.Page.Temporary') }}</span>
              <span class="ai-live-text" ref="liveTextRef">{{ liveDelta.text }}</span><span class="ai-live-cursor">▌</span>
              <span class="ai-live-hint">{{ $t('AiAgent.Page.Expand') }}</span>
            </template>
            <template v-else>
              <span class="ai-live-tag">{{ $t('AiAgent.Page.LiveReasoningFull') }}</span>
              <span class="ai-live-temp">{{ $t('AiAgent.Page.Temporary') }}</span>
              <div class="ai-live-chain">{{ liveDelta.text }}</div>
              <span class="ai-live-cursor chain">▌</span>
            </template>
          </div>
          <!-- 隐藏思考时的"仍在推理"提示（2026-09-17 新增）
               用户实测反馈："把思考过程关闭以后，整个会话过程里面就再也没有新的会话气泡显示了，
               一直停留在「思考过程显示已关闭」那里"。
               实情：关掉该开关后 AiAgent 仍在推理、也仍推工具调用/观察结果，只是不再推
               thought_delta 增量；而推理模型的 reply.Content 常为空（内容都在 reasoning 字段），
               于是"纯思考阶段"确实一个可见气泡都没有。这不是流断，但界面必须说清，
               否则用户无从区分"AI 在思考"与"界面/链路坏了"。 -->
          <div
            v-if="hiddenReasoningHint"
            class="ai-reasoning-hidden"
            :class="{ 'is-warn': hiddenReasoningHint.level === 'warn' }"
          >
            <span class="ai-rh-dot"></span>
            <span class="ai-rh-text">{{ hiddenReasoningHint.text }}</span>
          </div>
          <!-- 失败原因气泡（2026-09-14）：会话非正常结束时在事件流末尾明确告知原因 -->
          <div v-if="failureInfo" class="ai-fail-bubble">
            <div class="ai-fail-bubble-head">
              <span class="ai-fail-bubble-ico">✕</span>
              <span>{{ $t('VulnDetail.Field.Session') }}{{ failureInfo.label }}：{{ failureInfo.reason }}</span>
            </div>
            <div class="ai-fail-bubble-tip">{{ $t('AiAgent.Page.ReportFallbackHint') }}</div>
          </div>
          <div v-if="!events.length && !currentTask" class="ai-empty">{{ $t('AiAgent.Page.CreateTaskHint') }}</div>
        </div>
        <!-- 回到底部（2026-09-16）：手动上翻后自动跟随暂停，用此按钮显式恢复跟随并跳到最新事件 -->
        <button
          v-if="!streamPinned"
          class="ai-stream-jump"
          :title="$t('AiAgent.Page.BackToBottom')"
          @click="jumpToBottom"
        >
          <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14"/><path d="M19 12l-7 7-7-7"/></svg>
          {{ $t('AiAgent.Page.BackToBottom') }}
        </button>
      </div>

      <!-- 任务报告（2026-09-10：从右侧 380px 窄栏升级为铺满窗口宽度的 tab 视图）
           2026-09-13：① 样式重做（结论卡/分节/报告排版）；② 报告内 http_request 行下方补数据包代码块；
                       ③ 右键导出 Markdown / HTML / Word；④ 重放按钮美化 -->
      <div v-show="contentTab === 'report'" class="ai-report" @contextmenu.prevent="openReportMenu">
        <div class="ai-report-body">
        <div v-if="!mergedMode && (!currentTask || (!currentTask.ReportMarkdown && !currentTask.Conclusion))" class="ai-empty">
          {{ $t('AiAgent.Empty.ReportAfterDone') }}
          <div class="ai-report-hint">{{ $t('AiAgent.Page.ReportExportHint') }}</div>
        </div>
        <template v-else>
        <!-- 任务级合并报告头（2026-09-13）：点击左侧第一层任务「合并报告」进入 -->
        <div v-if="mergedMode" class="ai-report-summary">
          <div class="ai-report-titlebar">
            <span class="ai-report-title">{{ $t('AiAgent.Page.MergedReport') }}</span>
            <span class="ai-report-triggertag">{{ mergedTaskName || mergedTaskIde }}</span>
            <span class="ai-report-triggertag">{{ mergedSessions.length }} 个会话</span>
            <span class="ai-report-flex"></span>
            <button class="ai-replay-btn" @click="exitMergedReport">{{ $t('AiAgent.Page.BackToSingleSession') }}</button>
          </div>
          <div class="ai-report-row"><span class="ai-report-label">{{ $t('AiAgent.Page.Note') }}</span>
            <span>{{ $t('AiAgent.Page.MergedReportHint') }}</span></div>
        </div>
        <div v-else class="ai-report-summary">
          <div class="ai-report-titlebar">
            <span class="ai-report-title">{{ currentTask.DisplayName || currentTask.SessionTitle || currentTask.VulnName || $t('AiAgent.Page.AiTaskReport') }}</span>
            <span v-if="currentTask.TriggerType" class="ai-report-triggertag">{{ currentTask.TriggerType }}</span>
            <span class="ai-report-flex"></span>
            <span class="ai-report-exporthint" :title="$t('AiAgent.Page.RightClickExportHint')">{{ $t('AiAgent.Page.RightClickExport') }}</span>
          </div>
          <div class="ai-report-row">
            <span class="ai-report-label">{{ $t('AiAgent.Page.Conclusion') }}</span>
            <span class="ai-report-value" :class="currentTask.RiskConfirmed ? 'risk-yes' : 'risk-no'">
              {{ currentTask.RiskConfirmed ? $t('AiAgent.Result.RealExploitable') : $t('AiAgent.Result.NotConfirmedShort') }}
            </span>
          </div>
          <div class="ai-report-row">
            <span class="ai-report-label">{{ $t('AiAgent.Page.OneLiner') }}</span>
            <span>{{ currentTask.Conclusion }}</span>
          </div>
          <div v-if="currentTask.Evidence" class="ai-report-row ai-evidence">
            <span class="ai-report-label">{{ $t('AiAgent.Page.KeyEvidence') }}</span>
            <pre>{{ currentTask.Evidence }}</pre>
          </div>
        </div>
        <div class="ai-report-md" v-html="renderMd(mergedMode ? mergedReport : reportMarkdownAnnotated)"></div>
        <!-- HTTP 交互（报告重放联动，2026-08-29）：AI 请求原文一键发送到重放模块复现（合并模式不展示，避免跨会话混淆） -->
        <div v-if="!mergedMode && httpExchanges.length" class="ai-exchange-box">
          <div class="ai-exchange-header">HTTP 交互（{{ httpExchanges.length }}）</div>
          <div v-for="(ex, i) in httpExchanges" :key="i" class="ai-exchange-row">
            <span class="ai-exchange-method" :class="'m-' + (ex.Method || 'GET').toLowerCase()">{{ ex.Method || 'GET' }}</span>
            <span class="ai-exchange-url" :title="ex.URL">{{ truncate(ex.URL, 60) }}</span>
            <span v-if="ex.StatusCode" class="ai-exchange-status" :class="ex.StatusCode < 400 ? 'st-ok' : 'st-err'">{{ ex.StatusCode }}</span>
            <span v-if="ex.TimeMs" class="ai-exchange-time">{{ ex.TimeMs }}ms</span>
            <button class="ai-replay-btn" :title="$t('AiAgent.Page.SendToReplay')" @click="sendExchangeToReplay(ex)">
              <span class="ai-replay-icon">▶</span> {{ $t('common.replayLabel') }}
            </button>
          </div>
        </div>
        <!-- 代码审计发现（五期 2026-08-29）：粗筛引擎 + AI 验证结论 -->
        <div v-if="!mergedMode && auditFindings.length" class="ai-audit-box">
          <div class="ai-audit-header">代码审计发现（{{ auditFindings.length }}）</div>
          <div v-for="f in auditFindings" :key="f.Id" class="ai-audit-row" :class="'st-' + (f.Status || 'pending')">
            <div class="ai-audit-head">
              <span class="ai-audit-badge" :class="'lv-' + (f.RiskLevel || 0)">{{ auditLevelText(f.RiskLevel) }}</span>
              <span class="ai-audit-badge st">{{ auditStatusText(f.Status) }}</span>
              <span class="ai-audit-rule">{{ f.RuleName || f.RuleIde }}</span>
              <span class="ai-audit-loc mono">{{ f.File }}:{{ f.Line }}</span>
            </div>
            <pre v-if="f.Snippet" class="ai-audit-snippet mono">{{ f.Snippet }}</pre>
            <div v-if="f.AiNote" class="ai-audit-note">{{ f.AiNote }}</div>
          </div>
        </div>
        </template>
        </div><!-- /ai-report-body -->
      </div><!-- /ai-report -->
      </div><!-- /ai-content -->
      </div><!-- /ai-main-top -->

      <!-- 会话聊天框（2026-09-05 布局 v3）：位于右侧 AI 内容区（事件流+报告）下方，
           只针对当前选中的历史任务发送引导；宽度与右侧内容区一致（不跨任务列表列）。
           2026-09-14：disabled 只保留「未选中会话」这一条；会话已结束时由 InlineChatBox 内部
           渲染「启用继续对话」按钮并在启用前锁定输入。此前这里把结束态一并 disabled，
           用户看到"任务已结束，无法引导"后完全无法继续对话（用户反馈的问题）。 -->
      <div class="ai-chat-zone">
        <InlineChatBox
          :session-id="currentSessionId"
          :disabled="!currentSessionId"
          :status="currentTask?.Status || ''"
          :task-name="currentTask?.VulnName || ''"
          :stats="sessionStats"
          @request-stats="requestSessionStats"
        />
      </div>
    </div>
    </template>

    <!-- ===== 危险动作确认弹窗 ===== -->
    <div v-if="confirmDialog.visible" class="ai-confirm-mask" @click.self="rejectConfirm">
      <div class="ai-confirm-box">
        <div class="ai-confirm-title">{{ confirmDialog.options.length ? $t('AiAgent.Page.PlanTitle') : $t('AiAgent.Page.DangerConfirmTitle') }}</div>
        <!-- 方案选择（2026-12-27「变更前确认」）：AI 给出多个方案，推荐的排第一并默认选中；点一项即选中 -->
        <div v-if="confirmDialog.options.length" class="ai-plan-list">
          <label
            v-for="(o, i) in confirmDialog.options"
            :key="i"
            class="ai-plan-item"
            :class="{ selected: confirmDialog.choice === i, recommended: !!o.Recommended }"
            @click="confirmDialog.choice = i"
          >
            <span class="ai-plan-radio"></span>
            <span class="ai-plan-main">
              <span class="ai-plan-head">
                <span class="ai-plan-idx">{{ i + 1 }}</span>
                <span class="ai-plan-title">{{ o.Title }}</span>
                <span v-if="o.Recommended" class="ai-plan-rec">{{ $t('AiAgent.Page.PlanRecommended') }}</span>
              </span>
              <span v-if="o.Detail" class="ai-plan-detail">{{ o.Detail }}</span>
              <span v-if="o.Risk" class="ai-plan-risk">{{ $t('AiAgent.Page.PlanRisk') }}{{ o.Risk }}</span>
            </span>
          </label>
          <div class="ai-plan-tip">{{ $t('AiAgent.Page.PlanTip') }}</div>
        </div>
        <div class="ai-confirm-row"><span class="lbl">{{ $t('AiAgent.Page.Tool') }}</span><span class="val">{{ confirmDialog.tool }}</span></div>
        <div v-if="confirmDialog.url" class="ai-confirm-row"><span class="lbl">{{ $t('AiAgent.Page.TargetUrl') }}</span><span class="val">{{ confirmDialog.url }}</span></div>
        <div v-if="confirmDialog.args" class="ai-confirm-row"><span class="lbl">{{ $t('AiAgent.Page.Arguments') }}</span><pre class="val">{{ confirmDialog.args }}</pre></div>
        <!-- 风险分（2026-12-20）：代理侧确定性评分，0 = 未评分，不显示 -->
        <div v-if="confirmDialog.riskScore > 0" class="ai-confirm-risk" :class="`ai-confirm-risk--${riskLevelOf(confirmDialog.riskScore)}`">
          <div class="ai-confirm-risk-head">
            <span class="ai-confirm-risk-score">{{ confirmDialog.riskScore }}</span>
            <span class="ai-confirm-risk-lbl">{{ $t('AiAgent.Page.RiskScore') }}</span>
            <span class="ai-confirm-risk-level">{{ $t('AiAgent.Page.RiskLevel.' + riskLevelOf(confirmDialog.riskScore)) }}</span>
          </div>
          <div v-if="confirmDialog.riskReasons && confirmDialog.riskReasons.length" class="ai-confirm-risk-reasons">
            <span v-for="(r, i) in confirmDialog.riskReasons" :key="i" class="ai-confirm-risk-chip">{{ riskReasonText(r) }}</span>
          </div>
        </div>
        <div v-if="!confirmDialog.options.length" class="ai-confirm-tip">{{ $t('AiAgent.Page.ManualConfirmHint') }}</div>
        <div class="ai-confirm-actions">
          <button class="ai-btn ai-btn-secondary" @click="rejectConfirm">{{ confirmDialog.options.length ? $t('AiAgent.Page.PlanRejectAll') : $t('AiAgent.Page.Deny') }}</button>
          <button class="ai-btn ai-btn-primary" @click="approveConfirm">{{ confirmDialog.options.length ? $t('AiAgent.Page.PlanRunChosen') : $t('AiAgent.Page.Allow') }}</button>
        </div>
      </div>
    </div>

    <!-- ===== 节点卡 hover 详情浮层（2026-09-10 修复：Teleport 到 body 的 fixed 弹层） =====
         根因：.ai-node-bar 为 overflow-x:auto 滚动容器，CSS 规范下一轴非 visible 时另一轴强制变 auto，
         卡内 absolute 浮层会被裁剪且 z-index 无法逃逸滚动容器——任何 z-index 都救不回来，必须脱离文档流 -->
    <Teleport to="body">
      <div v-if="nodeTip.visible && nodeTip.agent" class="ai-node-tip-float" :style="{ top: nodeTip.y + 'px', left: nodeTip.x + 'px' }">
        <div class="ai-tip-head">{{ nodeTip.agent.NodeName || nodeTip.agent.NodeUUID }}</div>
        <div class="ai-tip-row"><span class="ai-tip-label">{{ $t('common.task') }}</span><span :class="isNodeFull(nodeTip.agent) ? 'ai-tip-val metric-warn' : 'ai-tip-val'">{{ nodeTip.agent.RunningTasks || 0 }} / {{ nodeTip.agent.MaxConcurrency || 2 }}</span></div>
        <div class="ai-tip-row"><span class="ai-tip-label">{{ $t('AiAgent.Page.Total') }}</span><span class="ai-tip-val">{{ nodeTip.agent.TotalTasks || 0 }}</span></div>
        <div class="ai-tip-row"><span class="ai-tip-label">{{ $t('AiAgent.Page.Heartbeat') }}</span><span class="ai-tip-val">{{ nodeTip.agent.LastHeartbeat ? heartbeatText(nodeTip.agent.LastHeartbeat) : '-' }}</span></div>
        <div class="ai-tip-hint">{{ $t('AiAgent.Page.ClickToFilterNode') }}</div>
      </div>
    </Teleport>

    <!-- ===== 历史任务右键菜单（2026-09-10）：会话=详情/重命名/删除；分组=删除全部会话。图标为内联 SVG（feather 风格） ===== -->
    <Teleport to="body">
      <div v-if="sessionMenu.visible" class="ai-session-menu" :style="{ top: sessionMenu.y + 'px', left: sessionMenu.x + 'px' }" v-ctx-fit>
        <template v-if="sessionMenu.type === 'session'">
          <div class="ai-session-menu-item" @click="startNewSession">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
            {{ $t('AiAgent.Page.NewSession') }}
          </div>
          <div class="ai-session-menu-sep"></div>
          <div class="ai-session-menu-item" @click="openSessionDetail">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>
            {{ $t('common.detail') }}
          </div>
          <div class="ai-session-menu-item" @click="startRenameSession">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17 3a2.828 2.828 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5L17 3z"/></svg>
            {{ $t('common.rename') }}
          </div>
          <div class="ai-session-menu-item ai-session-menu-danger" @click="deleteSession">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-2 14a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6M14 11v6"/><path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/></svg>
            {{ $t('common.delete') }}
          </div>
        </template>
        <template v-else-if="sessionMenu.type === 'group'">
          <div class="ai-session-menu-item" @click="startNewSession">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
            {{ $t('AiAgent.Page.NewSession') }}
          </div>
          <div class="ai-session-menu-sep"></div>
          <div class="ai-session-menu-item ai-session-menu-danger" @click="deleteGroup">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-2 14a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6M14 11v6"/><path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/></svg>
            删除全部会话（{{ sessionMenu.group?.count ?? 0 }}）
          </div>
        </template>
        <!-- 空白处右键：仅新建会话（2026-09-12） -->
        <template v-else>
          <div class="ai-session-menu-item" @click="startNewSession">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
            {{ $t('AiAgent.Page.NewSession') }}
          </div>
        </template>
      </div>
    </Teleport>

    <!-- ===== 会话详情弹窗（2026-09-11）：右键「详情」显示完整信息（会话名/具体时间/标签/状态/token 等） ===== -->
    <div v-if="sessionDetail.visible && sessionDetail.task" class="ai-rename-mask" @click.self="sessionDetail.visible = false">
      <div class="ai-detail-box">
        <div class="ai-rename-title">{{ $t('AiAgent.Page.SessionDetail') }}</div>
        <div class="ai-detail-rows">
          <div class="ai-detail-row"><span class="lbl">{{ $t('AiAgent.Page.SessionName') }}</span><span class="val">{{ sessionName(sessionDetail.task) }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('AiAgent.Page.ScanTask') }}</span><span class="val">{{ sessionDetail.task.TaskName || sessionDetail.task.TaskIde }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('common.vulnerability') }}</span><span class="val">{{ sessionDetail.task.VulnName || '-' }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('AiAgent.Page.SourceTag') }}</span><span class="val">{{ triggerLabel(sessionDetail.task.TriggerType) || '-' }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('common.status') }}</span><span class="val">{{ statusLabel(sessionDetail.task.Status) }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('AiAgent.Page.Conclusion') }}</span><span class="val">{{ sessionDetail.task.RiskConfirmed ? $t('AiAgent.Result.Exploitable') : $t('AiAgent.Result.NotConfirmed') }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('common.createTime') }}</span><span class="val">{{ sessionDetail.task.CreateTime || '-' }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('AiAgent.Page.EndTime') }}</span><span class="val">{{ sessionDetail.task.FinishTime || '-' }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('AiAgent.Page.Elapsed') }}</span><span class="val">{{ durationText(sessionDetail.task) }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('AiAgent.Page.TokenUsage') }}</span><span class="val">{{ sessionDetail.task.TokenUsage ? '🪙 ' + sessionDetail.task.TokenUsage : '-' }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('AiAgent.Page.ExecNode') }}</span><span class="val mono">{{ sessionDetail.task.AgentUUID || '-' }}</span></div>
          <div class="ai-detail-row"><span class="lbl">{{ $t('AiAgent.Page.SessionId') }}</span><span class="val mono">{{ sessionDetail.task.SessionId }}</span></div>
          <div v-if="sessionDetail.task.ErrorMsg" class="ai-detail-row"><span class="lbl">{{ $t('AiAgent.Page.FailureReason') }}</span><span class="val ai-detail-err">{{ sessionDetail.task.ErrorMsg }}</span></div>
          <div v-if="sessionDetail.task.Conclusion" class="ai-detail-row ai-detail-row-wide"><span class="lbl">{{ $t('AiAgent.Page.OneLinerConclusion') }}</span><span class="val">{{ sessionDetail.task.Conclusion }}</span></div>
        </div>
        <div class="ai-confirm-actions">
          <button class="ai-btn ai-btn-primary" @click="sessionDetail.visible = false">{{ $t('common.close') }}</button>
        </div>
      </div>
    </div>

    <!-- ===== 未签名外部工具启动告警（2026-09-19）=====
         场景：用户（或他人）绕过 GUI 直接把工具拷进 AiAgent/控制器的 externaltools 目录。
         这类工具没有控制器签名 → 不会被加载（AI 调不到），但必须在 GUI 启动后**明确告知用户**
         "这些工具没有签名、可能是恶意工具"，并询问是否授权自动签名。
         自动签名必须输入签名口令：否则"自动签名"会变成一个静默把签名机制作废的后门。 -->
    <div v-if="extWarnDialog.visible" class="ai-rename-mask" @click.self="extWarnDialog.visible = false">
      <div class="ai-extwarn-box">
        <div class="ai-extwarn-title">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
          {{ $t('AiAgent.ExtTool.StartupWarnTitle', { n: extWarnDialog.rows.length }) }}
        </div>
        <div class="ai-extwarn-sub">{{ $t('AiAgent.ExtTool.StartupWarnBody') }}</div>
        <div class="ai-extwarn-list">
          <label v-for="row in extWarnDialog.rows" :key="row.target + '/' + row.toolDir" class="ai-extwarn-row">
            <input v-model="row.checked" type="checkbox">
            <code>{{ row.toolDir }}</code>
            <span class="ai-extwarn-tag" :class="row.signStatus === 'verify_failed' ? 'bad' : 'unknown'">
              {{ row.signStatus === 'verify_failed' ? $t('AiAgent.ExtTool.BadgeFailed') : $t('AiAgent.ExtTool.BadgeUnsigned') }}
            </span>
            <span class="ai-extwarn-where">{{ row.targetName || row.target }}</span>
          </label>
        </div>
        <div class="ai-extwarn-field">
          <label>
            {{ extWarnDialog.needSetPass ? $t('AiAgent.ExtTool.NewSignPass') : $t('AiAgent.ExtTool.SignPass') }}
            <em>*</em>
          </label>
          <input
            ref="extWarnPassInput"
            v-model="extWarnDialog.pass"
            class="ai-rename-input"
            type="password"
            autocomplete="new-password"
            :placeholder="extWarnDialog.needSetPass ? $t('AiAgent.ExtTool.PhNewSignPass') : $t('AiAgent.ExtTool.PhSignPass')"
            @keyup.enter="confirmExtWarnSign"
          >
        </div>
        <div v-if="extWarnDialog.needSetPass" class="ai-extwarn-field">
          <label>{{ $t('AiAgent.ExtTool.ConfirmSignPass') }} <em>*</em></label>
          <input v-model="extWarnDialog.pass2" class="ai-rename-input" type="password" autocomplete="new-password">
        </div>
        <div class="ai-extwarn-tip">{{ $t('AiAgent.ExtTool.StartupWarnTip') }}</div>
        <div class="ai-confirm-actions">
          <button class="ai-btn ai-btn-secondary" @click="extWarnDialog.visible = false">
            {{ $t('AiAgent.ExtTool.StartupWarnSkip') }}
          </button>
          <button class="ai-btn ai-btn-primary" :disabled="extWarnDialog.busy" @click="confirmExtWarnSign">
            {{ extWarnDialog.busy ? $t('common.loadingDots') : $t('AiAgent.ExtTool.ConfirmSign') }}
          </button>
        </div>
      </div>
    </div>

    <!-- ===== 会话重命名弹窗（2026-09-10） ===== -->
    <div v-if="renameDialog.visible" class="ai-rename-mask" @click.self="renameDialog.visible = false">
      <div class="ai-rename-box">
        <div class="ai-rename-title">{{ $t('AiAgent.Page.RenameSession') }}</div>
        <input
          ref="renameInput"
          v-model="renameDialog.name"
          class="ai-rename-input"
          maxlength="64"
          :placeholder="$t('AiAgent.Page.RenamePlaceholder')"
          @keyup.enter="confirmRename"
          @keyup.esc="renameDialog.visible = false"
        >
        <div class="ai-rename-tip">{{ $t('AiAgent.Page.RenameClearHint') }}</div>
        <div class="ai-confirm-actions">
          <button class="ai-btn ai-btn-secondary" @click="renameDialog.visible = false">{{ $t('common.cancel') }}</button>
          <button class="ai-btn ai-btn-primary" @click="confirmRename">{{ $t('common.ok') }}</button>
        </div>
      </div>
    </div>

    <!-- ===== 新建会话弹窗（2026-09-12）：聊天 / URL 渗透测试 / 配置自检 ===== -->
    <div v-if="newSession.visible" class="ai-rename-mask" @click.self="newSession.visible = false">
      <div class="ai-newsession-box">
        <div class="ai-rename-title">{{ $t('AiAgent.Page.NewAiSession') }}</div>
        <div class="ai-newsession-modes">
          <button class="ai-newsession-mode" :class="{ active: newSession.mode === 'chat' }" @click="newSession.mode = 'chat'">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5z"/></svg>
            <span class="m-name">{{ $t('AiAgent.Page.FreeChat') }}</span>
            <span class="m-desc">{{ $t('AiAgent.Page.ChatModeHint') }}</span>
          </button>
          <button class="ai-newsession-mode" :class="{ active: newSession.mode === 'pentest' }" @click="newSession.mode = 'pentest'">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10.293 13.707a1 1 0 0 0 1.414 0L12 13.414l.293.293a1 1 0 0 0 1.414-1.414L13.414 12l.293-.293a1 1 0 1 0-1.414-1.414L12 10.586l-.293-.293a1 1 0 0 0-1.414 1.414L10.586 12l-.293.293a1 1 0 0 0 1 1.414z"/><path d="M12 2l8 4v6c0 5-3.5 8.5-8 10-4.5-1.5-8-5-8-10V6l8-4z"/></svg>
            <span class="m-name">{{ $t('AiAgent.Page.UrlPentest') }}</span>
            <span class="m-desc">{{ $t('AiAgent.Page.PentestModeHint') }}</span>
          </button>
          <button class="ai-newsession-mode" :class="{ active: newSession.mode === 'config' }" @click="newSession.mode = 'config'">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg>
            <span class="m-name">{{ $t('AiAgent.Page.ConfigSelfCheck') }}</span>
            <span class="m-desc">{{ $t('AiAgent.Page.SelfCheckHintShort') }}</span>
          </button>
        </div>
        <div class="ai-newsession-field">
          <label>{{ $t('AiAgent.Page.SessionNameOptional') }}</label>
          <input v-model="newSession.title" class="ai-rename-input" maxlength="64" :placeholder="newSession.mode === 'pentest' ? $t('AiAgent.Ph.DefaultPentest') : (newSession.mode === 'config' ? $t('AiAgent.Ph.DefaultConfigCheck') : $t('AiAgent.Ph.DefaultFreeChat'))">
        </div>
        <div class="ai-newsession-field">
          <label>{{ newSession.mode === 'pentest' ? $t('AiAgent.Page.TargetUrlPlaceholder') : (newSession.mode === 'config' ? $t('AiAgent.Page.ExtraNotePlaceholder') : $t('AiAgent.Page.ChatPlaceholder')) }}</label>
          <textarea
            ref="newSessionContentRef"
            v-model="newSession.content"
            class="ai-newsession-textarea"
            rows="4"
            :placeholder="newSession.mode === 'pentest' ? $t('AiAgent.Ph.ExamplePentest') : (newSession.mode === 'config' ? $t('AiAgent.Ph.ExampleConfigCheck') : $t('AiAgent.Ph.ExampleFreeChat'))"
          ></textarea>
        </div>
        <div class="ai-newsession-tip">
          {{ newSession.mode === 'pentest'
            ? $t('AiAgent.Page.TargetWhitelistHint')
            : (newSession.mode === 'config'
              ? $t('AiAgent.Page.SelfCheckHint')
              : $t('AiAgent.Page.FreeChatHint')) }}
        </div>
        <div class="ai-confirm-actions">
          <button class="ai-btn ai-btn-secondary" @click="newSession.visible = false">{{ $t('common.cancel') }}</button>
          <button class="ai-btn ai-btn-primary" @click="confirmNewSession">{{ $t('AiAgent.Page.CreateAndStart') }}</button>
        </div>
      </div>
    </div>

    <!-- AI 设置弹窗已下线（2026-09-01）：设置改为面板顶部「设置」tab 内嵌展示 -->

    <!-- 任务报告右键菜单：导出（2026-09-13） -->
    <div v-if="reportMenu" class="ai-report-menu" :style="{ left: reportMenu.x + 'px', top: reportMenu.y + 'px' }" v-ctx-fit @click.stop>
      <div class="ai-report-menu-title">{{ $t('AiAgent.Page.ExportTaskReport') }}</div>
      <button class="ai-report-menu-item" @click="doExportReport('md')">
        <span class="k">MD</span> {{ $t('AiAgent.Page.ExportMarkdown') }}<span class="ext">.md</span>
      </button>
      <button class="ai-report-menu-item" @click="doExportReport('html')">
        <span class="k">H</span> {{ $t('AiAgent.Page.ExportHtml') }}<span class="ext">.html</span>
      </button>
      <button class="ai-report-menu-item" @click="doExportReport('docx')">
        <span class="k">W</span> {{ $t('AiAgent.Page.ExportWord') }}<span class="ext">.docx</span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
const { t, locale } = useI18n()
// i18n 的 t 是全局翻译函数：本文件内函数参数一律不要命名为 t（会遮蔽它，
// 之后 t('Xxx.Yyy') 会抛 "t is not a function"）。会话记录参数用 rec，事件/来源用 kind。
const NL2 = String.fromCharCode(10)  // 换行（避免模板字面量转义在多轮改写中被吃掉）

// ===== 任务聚焦副本（2026-09-23）=====
// 空字符串 = 主面板（App.vue tab 16，行为与历史版本完全一致）；
// 非空 = 任务列表右键打开的 7000+ 动态页签副本，历史任务列表收窄到该 TaskIde。
const props = withDefaults(defineProps<{ focusTaskIde?: string }>(), { focusTaskIde: '' })
/** 是否为任务聚焦副本（决定副作用隔离：不注册全局监听、不弹非本人操作的提示） */
const isTaskFocusCopy = computed<boolean>(() => String(props.focusTaskIde || '').trim() !== '')

// 会话过程“来源侧”判定（2026-09-17）：左侧=AI 思考/操作/观察，右侧=系统自动发送/人工干预
// （纯函数 + tests/aiEventOrigin.test.ts 覆盖；模板只消费结果，不重复写 if/else）
import { eventOrigin, type AiEventOrigin } from '@/components/js/utils/aiEventOrigin'
import { eventBus } from '@/components/js/utils/eventBus'
import { exportReport, type ExportKind } from '@/components/js/utils/exportReport'
import { vulnIconKind, vulnIconSvg } from '@/components/js/utils/vulnIcon'
import { writeFileWithBackup } from '@/components/js/fileOperations'
import { insertEventOrdered as insertEventOrderedUtil, normalizeHistoryEvents } from '@/components/js/utils/aiEventStream'
// action 标签/来源判定（2026-09-16）：审计自动构建 POC 与普通工具调用区分展示
import { actionLabelOf, isAuditPocAction } from '@/components/js/utils/aiEventStream'
// AiTaskError 的"是否弹窗"判据（2026-09-16）：会话已存在则不弹窗（原因在会话里可见）
import { shouldAlertOnTaskError } from '@/components/js/utils/aiTaskStatus'
// 工作流作用域 → 会话列表（2026-09-17，纯函数带单测：树三层取错层级会静默显示错的工作流）
import { pickScopeSessions, countScopeSessions, filterTasksByTaskIde } from '@/components/js/utils/aiTaskScope'
import AiAgentSettings from './subcomponent/AiAgent/AiAgentSettings.vue'
import PromptGroupTab from './subcomponent/AiAgent/PromptGroupTab.vue'
import SkillLibTab from './subcomponent/AiAgent/SkillLibTab.vue'
import HardeningTab from './subcomponent/AiAgent/HardeningTab.vue'
import ScopeRequestTab from './subcomponent/AiAgent/ScopeRequestTab.vue'
import TrafficMonitorTab from './subcomponent/AiAgent/TrafficMonitorTab.vue'
// 流量监控总线（2027-01-02）：Type=traffic 的过程事件在这里并入，tab 未渲染时也不丢
import { pushTraffic } from './subcomponent/AiAgent/aiTrafficBus'
import NotifyTab from './subcomponent/AiAgent/NotifyTab.vue'
import WorkflowMindmap from './ai/WorkflowMindmap.vue'
// 隐藏思考时的"仍在推理"提示（2026-09-17）：开关状态由输入框写入、事件流读取，
// 文案是纯函数（有单测）。见 aiReasoningBus.ts / aiReasoningHint.ts 的说明。
import { reasoningDisplayOn } from './subcomponent/AiAgent/aiReasoningBus'
import { reasoningSilentHint } from '@/components/js/utils/aiReasoningHint'
import InlineChatBox from './subcomponent/AiAgent/InlineChatBox.vue'
// 外部工具调用面板（2026-09-19）：内置工具 tab 右侧区块，展示/下发/授权签名外部工具
import ExternalToolPanel from './subcomponent/AiAgent/ExternalToolPanel.vue'
import { cacheAiConfig, cacheAgentTools, getCachedAgentTools, cacheExtToolData, getCachedExtToolData, cacheSkillMeta, cachePromptGroupMeta } from './subcomponent/AiAgent/aiConfigBus'

// 任务记录
interface AiTaskRecord {
  SessionId: string
  TaskIde: string
  TaskName?: string      // 扫描任务名称（2026-09-11 折叠帘顶层显示；旧记录为空回退 TaskIde 短标识）
  VulnHash: string
  VulnName: string
  SessionTitle?: string  // AI 总结的会话名（2026-09-11 finish 工具 session_title；空=按触发类型+URL 回退）
  DisplayName?: string  // 用户自定义会话名（2026-09-10 历史任务右键重命名；空=未重命名）
  Status: string
  TriggerType?: string
  Question: string
  Conclusion: string
  RiskConfirmed: boolean
  Evidence: string
  ReportMarkdown: string
  TokenUsage: number
  CreateTime: string
  FinishTime: string
  ErrorMsg: string
  AgentUUID: string
  GuiUUID: string
  // 报告重放联动（2026-08-29）：步骤轨迹 + HTTP 交互记录
  StepsJson?: string
  HttpExchanges?: any[]
  // 代码审计粗筛发现（五期 2026-08-29）
  AuditFindings?: any[]
}

// 过程事件
interface AiProgressEvent {
  SessionId: string
  TaskIde: string
  VulnHash: string
  Seq: number
  Type: string
  Content: string
  Tool: string
  Args: string
  Url: string
  ScreenshotBase64: string
  PendingActionId: string
  CreateTime: string
  // Kind 动作来源（2026-09-16）：空 = ReAct 普通工具调用；'audit_poc' = 审计自动构建 POC。
  // 镜像：aiEventStream.ts 的 AI_EVENT_KIND_AUDIT_POC（Go 侧两处同名常量）。
  Kind?: string
  // Ref 关联身份（2026-09-17）：里程碑事件里为**发现级 Id**（f-0001），
  // 工作流思维导图据此把工具调用/POC 结果挂到对应漏洞分支下。
  // 镜像：Go 侧 AiAgent confType / 控制器 config 的 AiProgressEvent.Ref。
  Ref?: string
  // RiskScore / RiskReasons（2026-12-20）：confirm_request 事件的确定性风险分与命中理由；未评分为 0 / 空。
  // 镜像：Go 侧 AiAgent confType / 控制器 config 的 AiProgressEvent。
  RiskScore?: number
  RiskReasons?: string[]
  // Options 方案候选（2026-12-27「变更前确认」）：非空表示这是 propose_plan 发来的"请用户选方案"
  Options?: AiPlanOption[]
}

/** 方案候选（镜像 Go 侧 AiPlanOption） */
interface AiPlanOption { Title: string; Detail?: string; Risk?: string; Recommended?: boolean }

/** 风险档位（与代理侧 riskLevel 一致）：≥70 高、≥40 中、其余低 */
const riskLevelOf = (score: number): string => (score >= 70 ? 'High' : score >= 40 ? 'Medium' : 'Low')
/** 命中理由的中文标签 → 语言包键（代理侧理由形如「反弹 shell +60」，加分值保留原样） */
const riskReasonKeys: Record<string, string> = {
  '命令执行类工具': 'CmdTool', '破坏性系统操作': 'Destructive', '删除数据': 'DropData', '反弹 shell': 'ReverseShell',
  '提权': 'PrivEsc', '读取密钥/凭据': 'ReadSecret', '向外传输数据': 'Exfil', 'SQL 写/读文件': 'SqlWrite',
  '远程代码执行链': 'RceChain', '写入文件': 'FileWrite', '写状态请求': 'WriteMethod',
}
// 「写状态请求 POST +20」标签里带方法名：固定前缀走语言包，方法名原样保留
const riskWriteMethodPrefix = '写状态请求 '
const riskReasonText = (reason: string): string => {
  const m = /^(.*?)\s([+-]\d+)$/.exec(String(reason || ''))
  const label = m ? m[1] : String(reason || '')
  let text: string
  if (label.startsWith(riskWriteMethodPrefix)) {
    text = `${t('AiAgent.Page.RiskReason.WriteMethod')} ${label.slice(riskWriteMethodPrefix.length)}`
  } else {
    const key = riskReasonKeys[label]
    text = key ? t(`AiAgent.Page.RiskReason.${key}`) : label
  }
  return m ? `${text} ${m[2]}` : text
}

// AiAgent 节点（与 ScanNodeArr 字段一致，P4-T6 扩展 8 字段）
interface AgentNode {
  NodeUUID: string
  NodeName: string
  Hostname: string
  NodeIP: string
  NodeStatus: string
  // P4-T6 心跳/负载字段
  CpusPercent?: number
  MemPercent?: number
  RunningTasks?: number
  TotalTasks?: number
  LastHeartbeat?: number
  NodeLoad?: number
  MaxConcurrency?: number
}

const taskList = ref<AiTaskRecord[]>([])
const currentSessionId = ref<string>('')
const currentTask = ref<AiTaskRecord | null>(null)
const events = ref<AiProgressEvent[]>([])

// insertEventOrdered 按 Seq 有序插入一条实时事件，并按 Seq 去重（2026-09-15 新增）。
//
// 为什么不能直接 push：
//  1. **乱序**：控制器按 Seq 逐条转发，但用户点开会话时 GUI 会同时发起 GetAiHistory 回放
//     （events.value 被整体替换为文件内容）。回放与"实时事件"交错到达时，晚到的实时事件
//     Seq 可能小于已回放的尾部，push 会让过程流次序错乱（表现为消息"跑到上面去"或看不到）。
//  2. **重复**：同一事件可能既在实时通道到达、又在紧随其后的文件回放里出现，push 会出现两条
//     （用户消息气泡尤其明显）。
// 实现见 utils/aiEventStream.ts（含单测），这里只做事件流写入的统一入口。
const insertEventOrdered = (ev: AiProgressEvent): void => {
  insertEventOrderedUtil(events.value, ev)
}

// 失败原因气泡（2026-09-14）：会话非正常结束时，在事件流末尾明确告知失败原因
// （token 超预算 / 命中轮数上限 / LLM 调用失败 / 总超时 / 用户终止），
// 避免用户"根本不知道到底因为什么失败"。
const failureInfo = computed<{ label: string; reason: string } | null>(() => {
  const rec = currentTask.value
  if (!rec) return null
  const st = (rec.Status || '').toLowerCase()
  if (st !== 'failed' && st !== 'stopped' && st !== 'refused') return null
  const label = st === 'failed' ? t('AiAgent.Result.Failed') : (st === 'stopped' ? t('AiAgent.Page.Terminated') : t('AiAgent.Page.Rejected'))
  const reason = (rec.ErrorMsg || '').trim() || '未记录具体原因（会话未正常结束）'
  return { label, reason }
})

// 工具目录（2026-09-01 五 tab 重构新增 tools tab）：复用 aiConfigBus 缓存
// 2026-09-19：新增 external/toolDir/signStatus/usage/runtime 字段 —— 控制器上报的工具目录里
// 已包含外部工具（External=true），左侧列表按 external 过滤，外部工具交给右侧面板展示。
interface AgentToolBrief {
  name: string; description: string; exampleArgs?: string; perm?: number
  external?: boolean; toolDir?: string; signStatus?: string; usage?: string; runtime?: string
  languages?: Record<string, { description?: string }>
}
const agentTools = ref<AgentToolBrief[]>([])

const refreshAgentTools = (): void => {
  const cached = getCachedAgentTools() || []
  agentTools.value = cached.map((t: any) => ({
    name: String(t?.name || ''),
    description: String(t?.description || ''),
    exampleArgs: t?.exampleArgs ? String(t.exampleArgs) : '',
    perm: Number(t?.perm ?? 0),
    external: !!t?.external,
    toolDir: t?.toolDir ? String(t.toolDir) : '',
    signStatus: t?.signStatus ? String(t.signStatus) : '',
    usage: t?.usage ? String(t.usage) : '',
    runtime: t?.runtime ? String(t.runtime) : '',
    // 多语言描述块（2026-09-29）：控制器 CtlConfig/aiTools/aiTools.json → SetAiToolCatalog
    // 下发 AiAgent → 工具目录上报合并；缺当前语言时回退平面 description（基准语言）
    languages: (t?.languages && typeof t.languages === 'object') ? t.languages : undefined
  })).filter((t: AgentToolBrief) => t.name)
}

// toolDescText 内置工具描述按界面语言取（2026-09-29）：
// languages[locale].description → 平面 description（AiAgent 源码内嵌的基准语言文本）回退，
// 与控制器 config.AiToolInfo / 技能库 skillField 的字段级回退同语义
const toolDescText = (tool: AgentToolBrief): string => {
  const blk = tool.languages?.[String(locale.value || 'cn')]
  const v = blk && typeof blk.description === 'string' ? blk.description.trim() : ''
  return v || tool.description
}

// toolExampleText 示例入参（语言无关的典型调用 JSON）：控制器下发且工具目录上报合并后才有值；
// 未提供时返回空串（模板据此显示"未提供"文案，不再显示误导性的 '{}'）
const toolExampleText = (tool: AgentToolBrief): string => (tool.exampleArgs || '').trim()

// 权限等级文案与配色（与 AiAgent 侧 PermLevel 三档对应，0=完全访问 1=高危提示 2=完全用户确认）
const permText = (p: number): string => (p === 0 ? t('AiAgent.Sandbox.Full') : p === 1 ? t('AiAgent.Sandbox.HighRiskWarn') : t('AiAgent.Sandbox.ConfirmAll'))
const permClass = (p: number): string => (p === 0 ? 'safe' : p === 1 ? 'warn' : 'confirm')

// ===== 外部工具调用（2026-09-19）=====
// 左侧列表只显示**内置工具**：外部工具（External=true）由右侧 ExternalToolPanel 单独展示，
// 否则同一批工具会在左右两处重复出现，用户分不清哪个是"随程序带的"、哪个是"自己放的"。
const builtinAgentTools = computed<AgentToolBrief[]>(() => agentTools.value.filter(t => !(t as any).external))
const extToolPanelRef = ref<InstanceType<typeof ExternalToolPanel> | null>(null)
// 节点 UUID → 可读节点名（外部工具面板按节点分组展示各节点上的工具）
const agentNameMap = computed<Record<string, string>>(() => {
  const m: Record<string, string> = {}
  for (const a of onlineAgents.value) {
    if (a?.NodeUUID) m[a.NodeUUID] = String(a.NodeName || a.NodeUUID)
  }
  return m
})

// ===== 外部工具启动告警（2026-09-19）=====
// 只在**每次 GUI 加载**提示一次：用户点了"暂不处理"或签完名后，后续刷新不再弹，
// 避免每次切 tab/刷新都弹一次同样的窗（那会让用户条件反射地点"跳过"，反而失去警示作用）。
// 模块级变量（而非组件 ref）：组件被卸载重建时不重置——真正的语义是"本次 GUI 会话已提示过"。
let extWarnPrompted = false

interface ExtWarnRow { target: string; targetName: string; toolDir: string; name?: string; signStatus?: string; checked: boolean }
const extWarnPassInput = ref<HTMLInputElement | null>(null)
const extWarnDialog = ref<{
  visible: boolean; busy: boolean; needSetPass: boolean; pass: string; pass2: string; rows: ExtWarnRow[]
}>({ visible: false, busy: false, needSetPass: false, pass: '', pass2: '', rows: [] })

// 打开启动告警弹窗（未签名 + 验签失败都算"需要用户确认的可疑工具"）
const openExtWarnDialog = (rows: any[], passSet: boolean): void => {
  extWarnDialog.value = {
    visible: true, busy: false,
    needSetPass: !passSet,
    pass: '', pass2: '',
    rows: rows.map(r => ({
      target: String(r?.target || 'controller'),
      targetName: String(r?.targetName || ''),
      toolDir: String(r?.toolDir || ''),
      name: String(r?.name || ''),
      signStatus: String(r?.signStatus || 'unsigned'),
      checked: true
    })).filter(r => r.toolDir)
  }
  nextTick(() => extWarnPassInput.value?.focus())
}

const confirmExtWarnSign = (): void => {
  const d = extWarnDialog.value
  const chosen = d.rows.filter(r => r.checked)
  if (!chosen.length) {
    $alert.error(t('AiAgent.ExtTool.AuthorizeSignTitle'), t('AiAgent.ExtTool.NoSelection'))
    return
  }
  if (!d.pass) {
    $alert.error(t('AiAgent.ExtTool.AuthorizeSignTitle'), t('AiAgent.ExtTool.SignPassRequired'))
    return
  }
  if (d.needSetPass && d.pass.length < 6) {
    $alert.error(t('AiAgent.ExtTool.AuthorizeSignTitle'), t('AiAgent.ExtTool.SignPassTooShort'))
    return
  }
  if (d.needSetPass && d.pass !== d.pass2) {
    $alert.error(t('AiAgent.ExtTool.AuthorizeSignTitle'), t('AiAgent.ExtTool.SignPassMismatch'))
    return
  }
  const toolDirs: string[] = []
  const agentTools: Array<{ nodeUUID: string; toolDir: string }> = []
  for (const r of chosen) {
    if (r.target === 'controller') toolDirs.push(r.toolDir)
    else agentTools.push({ nodeUUID: r.target, toolDir: r.toolDir })
  }
  d.busy = true
  window.api?.TcpSend('MainGui', 'AutoSignAiExternalTool', '', '',
    JSON.stringify({
      CommandA: 'AutoSignAiExternalTool',
      Data: { pass: d.pass, setPass: d.needSetPass, toolDirs, agentTools, signNote: 'GUI 启动告警授权自动签名' }
    }))?.catch(() => { d.busy = false })
}

// 启动时拉一次外部工具清单（未签名工具告警的数据来源）
const checkExtToolUnsigned = (): void => {
  window.api?.TcpSend('MainGui', 'GetAiExternalToolList', '', '',
    JSON.stringify({ CommandA: 'GetAiExternalToolList', Data: {} }))?.catch(() => {})
}

const handleExtToolListResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'GetAiExternalToolListResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d || d.success === false) return
  cacheExtToolData(d)
  if (extWarnPrompted) return
  const rows = [...(d.unsigned || []), ...(d.verifyFailed || [])]
  if (!rows.length) return
  extWarnPrompted = true
  openExtWarnDialog(rows, !!d.signPassSet)
}

const handleExtToolSignResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'AutoSignAiExternalToolResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  extWarnDialog.value.busy = false
  // 口令只在这一次请求里用：无论成败都立刻清空，不留在内存/不回显
  extWarnDialog.value.pass = ''
  extWarnDialog.value.pass2 = ''
  if (d.success) {
    extWarnDialog.value.visible = false
    $alert.success(t('AiAgent.ExtTool.AuthorizeSignTitle'), String(d.message || ''))
  } else {
    $alert.error(t('AiAgent.ExtTool.AuthorizeSignTitle'), String(d.error || ''))
  }
}

// 在线节点：优先取 GetSetConfig 返回的 AiAgentArr，否则取 GetAiAgentConfigResult.Online
const onlineAgents = ref<AgentNode[]>([])
const selectedAgent = ref<string>('')

const aiConfig = ref<any>(null)
const hasAgent = computed(() => onlineAgents.value.length > 0)
const streamRef = ref<HTMLElement | null>(null)

// 子导航 tab（2026-09-01 四 tab 重构）：settings=设置 tasks=历史任务 prompts=提示词组 skills=技能库
// 默认落在历史任务（原主界面），配置类操作按需切换
const activeTab = ref<string>('tasks')

// 确认弹窗状态（同时仅一个）
// options 非空 = 方案选择弹窗（2026-12-27）：逐个列出候选方案让用户挑，choice = 当前选中的下标
const confirmDialog = ref<{
  visible: boolean; sessionId: string; pendingId: string; tool: string; url: string; args: string
  riskScore: number; riskReasons: string[]; options: AiPlanOption[]; choice: number
}>(
  { visible: false, sessionId: '', pendingId: '', tool: '', url: '', args: '', riskScore: 0, riskReasons: [], options: [], choice: 0 }
)

// 2026-09-05 移除「报告查看」tab：工作流报告已由历史任务事件流右侧报告视图承载，
// reportMarkdown/loadReport（HTTP 拉取 getWorkflowResult）一并删除。

// P4-T6 节点状态条辅助
// 点击节点卡片：过滤左侧任务历史（再点一次取消过滤）
const selectedNodeFilter = ref<string>('')
const toggleNodeFilter = (uuid: string): void => {
  selectedNodeFilter.value = selectedNodeFilter.value === uuid ? '' : uuid
}
// 任务聚焦副本的"显示全部会话"开关（本地，只影响本副本的列表视图，不碰主面板也不改树节点）
const focusShowAll = ref<boolean>(false)
/** 本副本是否正在按 TaskIde 收窄列表（聚焦副本 + 未点「显示全部会话」） */
const focusFilterOn = computed<boolean>(() => isTaskFocusCopy.value && !focusShowAll.value)
/**
 * 左侧任务历史列表（两级过滤）：
 *  ① 聚焦副本：按 `focusTaskIde` 精确收窄到该扫描任务（`filterTasksByTaskIde`，纯函数带单测）；
 *  ② 节点卡片过滤：按 AgentUUID 匹配（原有行为）。
 *
 * 为什么不把任务过滤下推到 GetAiTaskList 请求：回包 `GetAiTaskListResult` 不带请求关联字段
 * （没有 ReqId），多实例各发一份按任务过滤的请求会**互相覆盖**（后到的回包决定所有副本的列表），
 * 表现为"点了 A 任务却显示 B 任务的会话"。故一律取全局列表、各自本地过滤。
 */
const filteredTaskList = computed(() => {
  const byTask = focusFilterOn.value
    ? filterTasksByTaskIde(taskList.value, props.focusTaskIde)
    : taskList.value
  if (!selectedNodeFilter.value) return byTask
  return byTask.filter(rec => rec.AgentUUID === selectedNodeFilter.value)
})

// ===== 2026-09-11 任务历史三层折叠帘：扫描任务(任务名称) → 漏洞(漏洞名称) → 会话 =====
// 会话命名优先级：用户重命名 DisplayName > AI 总结 SessionTitle > 回退规则
// （代码审计→审计规则名（取 Question/SessionTitle 中的规则描述）/ 自动渗透→"自动渗透>URL" / 漏洞验证→漏洞 URL）。
interface VulnGroup {
  key: string          // TaskIde + '|' + VulnName
  vulnName: string
  latestStatus: string
  count: number
  tasks: AiTaskRecord[]
}
interface TaskGroup {
  key: string          // TaskIde
  taskName: string     // 任务名称（旧记录无 TaskName 回退 TaskIde 短标识）
  latestStatus: string
  count: number
  vulns: VulnGroup[]
}
const expandedGroups = ref<Set<string>>(new Set())      // 任务层 + 漏洞层共用展开集合（key 前缀区分）
const toggleGroup = (key: string): void => {
  const s = new Set(expandedGroups.value)
  if (s.has(key)) s.delete(key)
  else s.add(key)
  expandedGroups.value = s
}
// ===== 工作流作用域（2026-09-17 用户诉求）=====
//
// 用户原话："如果用户点击的是上级节点，比如说任务名称或漏洞名称，那么工作流日志里面应该显示
// 多条工作流——相当于需要把这个选中的节点的全部工作流都显示到这个工作流日志里面。"
//
// 于是上级节点（任务/漏洞）也具备"选中"语义：点击 = 展开/收起 + 把该节点设为工作流作用域。
// 会话节点仍是单会话作用域；作用域决定「工作流日志」页签渲染单会话树还是多会话合并树。
interface FlowScope {
  kind: 'session' | 'vuln' | 'task'
  key: string      // 会话=SessionId / 漏洞=TaskIde|漏洞名 / 任务=TaskIde
  title: string    // 会话名 / 漏洞名 / 任务名
}
const flowScope = ref<FlowScope | null>(null)
/** 作用域是否为"上级节点"（多工作流视图） */
const isParentScope = computed<boolean>(() => flowScope.value?.kind === 'vuln' || flowScope.value?.kind === 'task')
/** 作用域下的全部会话（按当前列表顺序；上限 scopeSessionLimit 条，防 UI/请求风暴） */
const scopeSessionLimit = 20
const scopeSessions = computed<AiTaskRecord[]>(() =>
  pickScopeSessions<AiTaskRecord>(taskGroups.value, flowScope.value, scopeSessionLimit))
/** 作用域下会话的真实总数（可能大于 scopeSessions.length，用于"仅显示前 N 条"提示） */
const scopeSessionTotal = computed<number>(() =>
  countScopeSessions(taskGroups.value, flowScope.value))
// 每个会话的历史事件缓存（避免反复点同一个上级节点就重新拉一遍）
const scopeHistoryCache = new Map<string, any[]>()
const scopeWorkflows = ref<{ title: string; status?: string; meta?: string; events: any[]; task: any }[]>([])
const scopeLoading = ref<{ done: number; total: number } | null>(null)
let scopeLoadToken = 0   // 作用域切换竞态令牌：旧作用域的迟到响应不得覆盖新作用域

// 点击「任务」层节点：展开/收起 + 设为作用域（该任务下全部会话的工作流）
const selectTaskGroup = (g: TaskGroup): void => {
  toggleGroup(g.key)
  flowScope.value = { kind: 'task', key: g.key, title: g.taskName }
  void loadScopeWorkflows()
}
// 点击「漏洞」层节点：同上（范围收窄到该漏洞名下的会话）
const selectVulnGroup = (g: TaskGroup, vg: VulnGroup): void => {
  toggleGroup(vg.key)
  flowScope.value = { kind: 'vuln', key: vg.key, title: `${vg.vulnName}（${g.taskName}）` }
  void loadScopeWorkflows()
}

/**
 * 批量拉取当前作用域下各会话的历史事件（构建多工作流导图用）。
 *
 * 三个约束：
 *  1. **不影响当前选中的会话**：走独立的 tcpBus 订阅按 sessionId 配对，不碰 events/currentTask；
 *  2. **并发受限**：一次最多 scopeFetchConcurrency 个在途请求（控制器要读文件，串行太慢、
 *     全并发又会把 TCP 通道挤满）；单条超时 scopeFetchTimeoutMs 后按"无事件"降级，不阻塞整体；
 *  3. **缓存 + 令牌**：同一会话只拉一次；作用域切换后迟到的响应被令牌丢弃（否则会出现
 *     "点了 A 任务、显示 B 任务的工作流"）。
 */
const scopeFetchConcurrency = 4
const scopeFetchTimeoutMs = 8000
const fetchSessionHistoryOnce = (t: AiTaskRecord): Promise<any[]> => {
  const cached = scopeHistoryCache.get(t.SessionId)
  if (cached) return Promise.resolve(cached)
  return new Promise((resolve) => {
    let off: (() => void) | null = null
    let settled = false
    const finish = (events: any[]): void => {
      if (settled) return
      settled = true
      if (timer) clearTimeout(timer)
      if (off) off()
      scopeHistoryCache.set(t.SessionId, events)
      resolve(events)
    }
    const timer = setTimeout(() => finish([]), scopeFetchTimeoutMs)
    off = tcpBus.on('GetAiHistoryResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
      if (c2 !== 'GetAiHistoryResult' || !data) return
      const d = unwrapAiPayload(data)
      if (!d || d.sessionId !== t.SessionId) return
      finish(normalizeHistoryEvents(d.events).map((x: any) => ({ ...x })))
    }, false) // replayHistory=false：批量拉取只认本次请求的响应，避免历史回放喂进旧结果
    window.api?.TcpSend('MainGui', 'GetAiHistory', '', '',
      JSON.stringify({ CommandA: 'GetAiHistory', Data: { TaskIde: t.TaskIde || '', SessionId: t.SessionId } }))
      .catch(() => finish([]))
  })
}

const loadScopeWorkflows = async (): Promise<void> => {
  const sc = flowScope.value
  if (!sc || sc.kind === 'session') {
    scopeWorkflows.value = []
    scopeLoading.value = null
    return
  }
  const list = scopeSessions.value
  const token = ++scopeLoadToken
  scopeLoading.value = { done: 0, total: list.length }
  const out: { title: string; status?: string; meta?: string; events: any[]; task: any }[] = []
  let cursor = 0
  const worker = async (): Promise<void> => {
    while (cursor < list.length) {
      const t = list[cursor++]
      const events = await fetchSessionHistoryOnce(t)
      if (token !== scopeLoadToken) return // 作用域已切换：丢弃本次结果
      out.push({
        title: sessionName(t),
        status: t.Status,
        meta: [String(t.TriggerType || '').trim(), t.TokenUsage ? `${t.TokenUsage} tokens` : ''].filter(Boolean).join(' · '),
        events,
        task: t,
      })
      scopeLoading.value = { done: Math.min(list.length, (scopeLoading.value?.done || 0) + 1), total: list.length }
    }
  }
  await Promise.all(Array.from({ length: Math.min(scopeFetchConcurrency, list.length) }, () => worker()))
  if (token !== scopeLoadToken) return
  // 会话顺序按列表顺序还原（并发完成顺序是乱的，导图分支顺序必须稳定）
  const order = new Map(list.map((t, i) => [t.SessionId, i]))
  out.sort((a, b) => (order.get(a.task?.SessionId) ?? 0) - (order.get(b.task?.SessionId) ?? 0))
  scopeWorkflows.value = out
  scopeLoading.value = { done: list.length, total: list.length }
}

// 会话显示名：DisplayName > SessionTitle > 回退规则（不再用时间做会话名）
const sessionName = (rec: AiTaskRecord): string => {
  if (rec.DisplayName) return rec.DisplayName
  if (rec.SessionTitle) return rec.SessionTitle
  // 回退：任务级伪漏洞（VulnHash="AI 渗透分析"）→ 按触发类型命名；漏洞级 → 漏洞名+URL
  if (rec.VulnHash && rec.VulnHash.startsWith('aitask-')) {
    if (rec.TriggerType === '代码审计构建POC') return t('AiAgent.Page.CaAnalyzePoc')
    if (rec.TriggerType === 'SCA组件漏洞扫描') return t('AiAgent.Page.ScaScan')
    return t('AiAgent.Page.AutoPentest')
  }
  const url = (rec as any).VulnUrl || ''
  if (url) return `${rec.VulnName || '漏洞'} ${url}`
  return rec.VulnName || t('common.vulnerability')
}
// 任务级伪漏洞会话（VulnHash=aitask-）在「任务历史」第二层的分组名（2026-09-13 修正）：
// 控制器按任务开关命名——仅勾代码审计 → 「代码审计构建POC」，仅勾 SCA → 「SCA组件漏洞扫描」
//（2026-10-25），勾了 AI 渗透 → 「AI 渗透分析」。
// 旧实现把该组硬编码为「AI 渗透分析」，代码审计会话的分组名因此不对。
// 历史会话（VulnName 仍是旧文案）回退 TriggerType，最后才回退旧文案；两处分组逻辑共用本函数。
const taskLevelGroupKey = (rec: AiTaskRecord): string => {
  if (!(rec.VulnHash && rec.VulnHash.startsWith('aitask-'))) return rec.VulnName || t('AiAgent.Result.UnknownVuln')
  const name = String(rec.VulnName || '').trim()
  if (name && name !== 'AI 渗透分析') return name
  if (String(rec.TriggerType || '').trim() === '代码审计构建POC') return '代码审计构建POC'
  if (String(rec.TriggerType || '').trim() === 'SCA组件漏洞扫描') return 'SCA组件漏洞扫描'
  return t('AiAgent.Page.AiPentest')
}
const taskGroups = computed<TaskGroup[]>(() => {
  const map = new Map<string, Map<string, AiTaskRecord[]>>()
  for (const t of filteredTaskList.value) {
    const taskKey = t.TaskIde || t.SessionId
    let vulnMap = map.get(taskKey)
    if (!vulnMap) {
      vulnMap = new Map()
      map.set(taskKey, vulnMap)
    }
    // 漏洞分组键：任务级伪漏洞会话按开关归入「代码审计构建POC」或「AI 渗透分析」组
    const vulnKey = taskLevelGroupKey(t)
    let arr = vulnMap.get(vulnKey)
    if (!arr) {
      arr = []
      vulnMap.set(vulnKey, arr)
    }
    arr.push(t)
  }
  const out: TaskGroup[] = []
  for (const [key, vulnMap] of map) {
    const all: AiTaskRecord[] = []
    const vulns: VulnGroup[] = []
    for (const [vk, tasks] of vulnMap) {
      all.push(...tasks)
      vulns.push({
        key: key + '|' + vk,
        vulnName: vk,
        latestStatus: tasks[0]?.Status || 'running',
        count: tasks.length,
        tasks,
      })
    }
    // 顶层任务名：TaskName 列（新记录）> 列表内任意记录的任务名 > TaskIde 短标识
    const taskName = all.find(t => t.TaskName)?.TaskName || (key.length > 18 ? key.slice(0, 18) + '…' : key)
    out.push({
      key,
      taskName,
      latestStatus: all[0]?.Status || 'running',
      count: all.length,
      vulns,
    })
  }
  return out
})
// 展开指定会话所属的任务层与漏洞层（选中会话/新事件自动切换时调用）
const expandGroupOf = (t: AiTaskRecord): void => {
  const taskKey = t.TaskIde || t.SessionId
  const vulnKey = taskLevelGroupKey(t)
  const need = [taskKey, taskKey + '|' + vulnKey]
  const s = new Set(expandedGroups.value)
  let changed = false
  for (const k of need) {
    if (!s.has(k)) {
      s.add(k)
      changed = true
    }
  }
  if (changed) expandedGroups.value = s
}
const isNodeFull = (a: AgentNode): boolean => {
  const cap = a.MaxConcurrency || 2
  return (a.RunningTasks || 0) >= cap
}
const barStyle = (v: number, max: number): Record<string, string> => {
  const pct = Math.max(0, Math.min(100, (v / max) * 100))
  return { width: pct + '%' }
}
const loadClass = (v: number): string => {
  if (v >= 85) return 'metric-crit'
  if (v >= 70) return 'metric-warn'
  return ''
}
const heartbeatText = (ms: number): string => {
  if (!ms) return '-'
  const age = Date.now() - ms
  if (age < 0) return t('AiAgent.Time.JustNow')
  if (age < 1000) return t('AiAgent.Time.JustNow')
  if (age < 60_000) return Math.floor(age / 1000) + t('AiAgent.Time.SecondsAgo')
  if (age < 3_600_000) return Math.floor(age / 60_000) + t('AiAgent.Time.MinutesAgo')
  return Math.floor(age / 3_600_000) + t('AiAgent.Time.HoursAgo')
}

// ===== 节点卡 hover 详情（2026-09-10 修复遮挡）：Teleport 到 body 的 fixed 弹层 =====
// 根因：.ai-node-bar 是 overflow-x:auto 滚动容器，CSS 规范下一轴非 visible 时另一轴强制变 auto，
// 卡内 absolute 浮层会被裁剪、z-index 无法逃逸滚动容器——必须脱离文档流才能浮在任务历史之上。
const nodeTip = ref<{ visible: boolean; x: number; y: number; agent: AgentNode | null }>(
  { visible: false, x: 0, y: 0, agent: null }
)
const showNodeTip = (e: MouseEvent, a: AgentNode): void => {
  const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
  // 右边缘防溢出：弹层宽约 230px，贴近窗口右侧时左移
  const x = Math.min(rect.left, Math.max(8, window.innerWidth - 250))
  nodeTip.value = { visible: true, x, y: rect.bottom + 6, agent: a }
}
const hideNodeTip = (): void => {
  nodeTip.value.visible = false
}

// ===== 历史任务右键菜单（2026-09-10）：会话=重命名/删除；分组=删除全部会话 =====
const sessionMenu = ref<{ visible: boolean; x: number; y: number; type: 'session' | 'group' | 'blank'; task: AiTaskRecord | null; group: TaskGroup | null }>(
  { visible: false, x: 0, y: 0, type: 'session', task: null, group: null }
)
const openSessionMenu = (e: MouseEvent, t: AiTaskRecord): void => {
  // 右边缘/下边缘防溢出
  const x = Math.min(e.clientX, Math.max(8, window.innerWidth - 180))
  const y = Math.min(e.clientY, Math.max(8, window.innerHeight - 100))
  sessionMenu.value = { visible: true, x, y, type: 'session', task: t, group: null }
}
const openGroupMenu = (e: MouseEvent, g: TaskGroup): void => {
  const x = Math.min(e.clientX, Math.max(8, window.innerWidth - 220))
  const y = Math.min(e.clientY, Math.max(8, window.innerHeight - 100))
  sessionMenu.value = { visible: true, x, y, type: 'group', task: null, group: g }
}
const closeSessionMenu = (): void => {
  sessionMenu.value.visible = false
}

// ===== 2026-09-11 相对时间 + 会话详情 =====
// relTime 创建时间转相对时长（刚刚/N分钟/N小时/N天，超30天给日期），列表省空间；
// 悬浮 title 仍显示完整 "yyyy-MM-dd HH:mm:ss"。
const parseTime = (s: string): Date | null => {
  if (!s) return null
  const d = new Date(s.replace(' ', 'T'))
  return isNaN(d.getTime()) ? null : d
}
const relTime = (s: string): string => {
  const d = parseTime(s)
  if (!d) return s || '-'
  const diff = Date.now() - d.getTime()
  if (diff < 60 * 1000) return t('AiAgent.Time.JustNow')
  if (diff < 60 * 60 * 1000) return Math.floor(diff / 60000) + t('AiAgent.Time.Minute')
  if (diff < 24 * 60 * 60 * 1000) return Math.floor(diff / 3600000) + t('AiAgent.Time.Hour')
  if (diff < 30 * 24 * 60 * 60 * 1000) return Math.floor(diff / 86400000) + t('AiAgent.Time.Day')
  return s.slice(0, 10) //超30天给日期
}
// durationText 会话耗时（创建→结束；未结束的用当前时间）
const durationText = (rec: AiTaskRecord): string => {
  const start = parseTime(rec.CreateTime)
  if (!start) return '-'
  const end = parseTime(rec.FinishTime) || new Date()
  let sec = Math.max(0, Math.floor((end.getTime() - start.getTime()) / 1000))
  if (sec < 60) return sec + t('AiAgent.Time.Second')
  const d = Math.floor(sec / 86400)
  sec %= 86400
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const parts: string[] = []
  if (d) parts.push(d + t('AiAgent.Time.Day'))
  if (h) parts.push(h + t('AiAgent.Time.Hour'))
  if (m && !d) parts.push(m + t('AiAgent.Time.Minute')) //超1天时分钟没有信息量
  return parts.join(' ') || t('AiAgent.Time.ZeroSeconds')
}
// 会话详情弹窗（右键菜单「详情」）：完整时间/标签/状态/结论/节点/失败原因
const sessionDetail = ref<{ visible: boolean; task: AiTaskRecord | null }>({ visible: false, task: null })
const openSessionDetail = (): void => {
  const t = sessionMenu.value.task
  closeSessionMenu()
  if (!t) return
  sessionDetail.value = { visible: true, task: t }
}

// ===== 2026-09-12 新建会话（历史任务区右键「新建会话」：聊天 / URL 渗透测试 / 配置自检） =====
// 会话不依赖扫描任务与漏洞：控制器用 adhoc- 前缀合成 TaskIde，GUI 历史任务树天然分组显示。
const newSession = ref<{ visible: boolean; mode: 'chat' | 'pentest' | 'config'; title: string; content: string }>(
  { visible: false, mode: 'chat', title: '', content: '' }
)
const newSessionContentRef = ref<HTMLTextAreaElement | null>(null)
const startNewSession = (): void => {
  closeSessionMenu()
  newSession.value = { visible: false, mode: 'chat', title: '', content: '' }
  newSession.value.visible = true
  nextTick(() => newSessionContentRef.value?.focus())
}
const confirmNewSession = (): void => {
  const m = newSession.value.mode
  const content = newSession.value.content.trim()
  if (m === 'pentest' && !content) {
    $alert.warning(t('AiAgent.Page.UrlPentest'), t('AiAgent.Page.TargetUrlRequired'))
    return
  }
  window.api?.TcpSend('MainGui', 'AiNewSession', '', '', JSON.stringify({
    CommandA: 'AiNewSession',
    Data: { Mode: m, Title: newSession.value.title.trim(), Question: content }
  }))?.catch(() => {})
  newSession.value.visible = false
  // 稍后刷新历史列表以显示新会话（控制器异步落库下发）
  setTimeout(() => loadTaskList(), 1200)
}
// 空白处右键：仅「新建会话」（点击任务组/会话已有各自菜单）
const openBlankMenu = (e: MouseEvent): void => {
  e.preventDefault()
  const x = Math.min(e.clientX, Math.max(8, window.innerWidth - 180))
  const y = Math.min(e.clientY, Math.max(8, window.innerHeight - 80))
  sessionMenu.value = { visible: true, x, y, type: 'blank', task: null, group: null }
}

// 会话重命名弹窗
const renameInput = ref<HTMLInputElement | null>(null)
const renameDialog = ref<{ visible: boolean; sessionId: string; name: string }>(
  { visible: false, sessionId: '', name: '' }
)
const startRenameSession = (): void => {
  const t = sessionMenu.value.task
  closeSessionMenu()
  if (!t) return
  renameDialog.value = { visible: true, sessionId: t.SessionId, name: t.DisplayName || '' }
  nextTick(() => renameInput.value?.focus())
}
const confirmRename = (): void => {
  if (!renameDialog.value.sessionId) return
  lastRenamedSessionId = renameDialog.value.sessionId // 关联回包（多实例下只有发起方弹失败提示）
  window.api?.TcpSend('MainGui', 'RenameAiTask', '', '',
    JSON.stringify({ CommandA: 'RenameAiTask', Data: { SessionId: renameDialog.value.sessionId, DisplayName: renameDialog.value.name.trim() } }))?.catch(() => {})
  renameDialog.value.visible = false
}
// 重命名回包的发起方关联（见 handleRenameAiTaskResult）
let lastRenamedSessionId = ''

// 删除会话（硬删除；执行中的会话控制器会拒绝并回传原因）
const deleteSession = async (): Promise<void> => {
  const rec = sessionMenu.value.task
  closeSessionMenu()
  if (!rec) return
  const title = rec.DisplayName || rec.VulnName || rec.CreateTime
  const ok = await $alert.confirm(t('AiAgent.Page.DeleteAiSession'), t('AiAgent.Confirm.DeleteSession', { title }))
  if (!ok) return
  lastDeletedSessionId = rec.SessionId
  window.api?.TcpSend('MainGui', 'DeleteAiTask', '', '',
    JSON.stringify({ CommandA: 'DeleteAiTask', Data: { SessionId: rec.SessionId } }))?.catch(() => {})
}

// ===== 多选删除（2026-12-20）：历史任务列表标题栏「☑」开启多选模式，勾选会话后批量删除 =====
const multiSelect = ref(false)
const selectedIds = ref<Set<string>>(new Set())
// 可勾选范围 = 当前过滤后的全部会话
const allSelected = computed(() => filteredTaskList.value.length > 0 && filteredTaskList.value.every(t => selectedIds.value.has(t.SessionId)))
const toggleMultiSelect = (): void => {
  multiSelect.value = !multiSelect.value
  if (!multiSelect.value) selectedIds.value = new Set()
}
const toggleSelect = (sessionId: string): void => {
  const next = new Set(selectedIds.value)
  if (next.has(sessionId)) next.delete(sessionId)
  else next.add(sessionId)
  selectedIds.value = next
}
const toggleSelectAll = (): void => {
  if (allSelected.value) {
    selectedIds.value = new Set()
    return
  }
  selectedIds.value = new Set(filteredTaskList.value.map(t => t.SessionId))
}
const deleteSelected = async (): Promise<void> => {
  const ids = [...selectedIds.value]
  if (!ids.length) return
  const ok = await $alert.confirm(t('AiAgent.Page.DeleteSelected'), t('AiAgent.Page.ConfirmDeleteSelected', { n: ids.length }))
  if (!ok) return
  pendingDeleteSelected = ids
  window.api?.TcpSend('MainGui', 'DeleteAiTasks', '', '',
    JSON.stringify({ CommandA: 'DeleteAiTasks', Data: { SessionIds: ids } }))?.catch(() => {})
}
let pendingDeleteSelected: string[] = []
const handleDeleteAiTasksResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'DeleteAiTasksResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  const initiatedHere = pendingDeleteSelected.length > 0
  const ids = new Set(pendingDeleteSelected)
  // 当前查看的会话在删除清单内（且回包成功）时，停流式推送并清空右侧事件流
  if (d.Success && currentSessionId.value && ids.has(currentSessionId.value)) {
    sendStreamCtrl(currentSessionId.value, false)
    currentSessionId.value = ''
    currentTask.value = null
    events.value = []
  }
  if (initiatedHere) {
    if (d.Success) $alert.success(t('AiAgent.Page.DeleteSelected'), d.Message || t('AiAgent.Page.SessionDeleted'), 2000)
    else $alert.error(t('AiAgent.Page.DeleteSessionFailed'), d.Message || t('AiAgent.Result.UnknownReason'))
  }
  pendingDeleteSelected = []
  selectedIds.value = new Set()
  loadTaskList()
}

// 删除/重命名回包（控制器统一 {Success, Message}）：
// 成功刷新任务列表；删除的会话正被查看时清空右侧事件流，避免展示已删除内容
//
// 2026-09-23（多实例）：这些回包是**全局扇出**的（tcpBus.broadcast 无接收方过滤），
// 主面板与每个任务聚焦副本都会收到。提示文案只应由**发起该请求的实例**弹，
// 否则一次「删除会话」会同时弹出 N 个成功提示（N=打开着的 AI 页签数）。
// 判据用各自的 pending 变量：没发起过的实例该变量为空 → 只刷新列表、不弹提示。
let lastDeletedSessionId = ''
const handleDeleteAiTaskResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'DeleteAiTaskResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  const initiatedHere = !!lastDeletedSessionId
  if (d.Success) {
    if (lastDeletedSessionId && currentSessionId.value === lastDeletedSessionId) {
      sendStreamCtrl(currentSessionId.value, false)
      currentSessionId.value = ''
      currentTask.value = null
      events.value = []
    }
    if (initiatedHere) $alert.success(t('AiAgent.Page.DeleteSession'), d.Message || t('AiAgent.Page.SessionDeleted'), 2000)
    loadTaskList()
  } else if (initiatedHere) {
    $alert.error(t('AiAgent.Page.DeleteSessionFailed'), d.Message || t('AiAgent.Result.UnknownReason'))
  }
  lastDeletedSessionId = ''
}

// 删除任务分组（2026-09-10）：硬删除该 TaskIde 下全部会话；执行中会话存在时控制器拒绝
let lastDeletedGroupTaskIde = ''
const deleteGroup = async (): Promise<void> => {
  const g = sessionMenu.value.group
  closeSessionMenu()
  if (!g) return
  const ok = await $alert.confirm(t('AiAgent.Page.DeleteTaskGroup'), t('AiAgent.Confirm.DeleteAllSessions', { n: g.count }))
  if (!ok) return
  lastDeletedGroupTaskIde = g.key
  // 同时带上分组内全部会话 ID：TaskIde 为空的会话（adhoc/MCP 自由渗透）以 SessionId 作分组键，
  // 仅按 TaskIde 删除会命中 0 行（此前一直提示「已删除 0 个会话」）
  const sessionIds: string[] = []
  for (const vg of g.vulns) for (const s of vg.tasks) sessionIds.push(s.SessionId)
  window.api?.TcpSend('MainGui', 'DeleteAiTaskGroup', '', '',
    JSON.stringify({ CommandA: 'DeleteAiTaskGroup', Data: { TaskIde: g.key, SessionIds: sessionIds } }))?.catch(() => {})
}
const handleDeleteAiTaskGroupResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'DeleteAiTaskGroupResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  // 同 handleDeleteAiTaskResult：提示只在发起实例弹（多实例下避免"一次操作弹 N 个提示"）
  const initiatedHere = !!lastDeletedGroupTaskIde
  if (d.Success) {
    // 当前查看的会话属于被删分组时，停流式推送并清空右侧事件流
    if (lastDeletedGroupTaskIde && currentTask.value?.TaskIde === lastDeletedGroupTaskIde) {
      if (currentSessionId.value) sendStreamCtrl(currentSessionId.value, false)
      currentSessionId.value = ''
      currentTask.value = null
      events.value = []
      expandedGroups.value = new Set()
    }
    if (initiatedHere) $alert.success(t('AiAgent.Page.DeleteTaskGroup'), d.Message || t('AiAgent.Page.Deleted'), 2000)
    loadTaskList()
  } else if (initiatedHere) {
    $alert.error(t('AiAgent.Page.DeleteTaskGroupFailed'), d.Message || t('AiAgent.Result.UnknownReason'))
  }
  lastDeletedGroupTaskIde = ''
}
const handleRenameAiTaskResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'RenameAiTaskResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  // 同删除：失败提示只在发起实例弹（成功本就无提示，只刷新列表）
  if (d.Success) {
    loadTaskList()
  } else if (lastRenamedSessionId) {
    $alert.error(t('AiAgent.Page.RenameFailed'), d.Message || t('AiAgent.Result.UnknownReason'))
  }
  lastRenamedSessionId = ''
}

// 状态徽标文本
const statusLabel = (s: string): string => {
  switch (s) {
    case 'queued': return t('AiAgent.Status.Queued')
    case 'running': return t('AiAgent.Page.Running')
    case 'done': return t('AiAgent.Status.Done')
    case 'failed': return t('AiAgent.Result.Failed')
    case 'stopped': return t('AiAgent.Page.Terminated')
    case 'refused': return t('AiAgent.Page.Rejected')
    default: return s || t('AiAgent.Page.Running')
  }
}

// 2026-09-11 会话来源标签（TriggerType）语义修正：
//   漏洞验证 = 扫描节点发现漏洞后请 AI 判定真伪/复现（误报判定，漏洞仍在扫描结果中，另有 AI 验证标签）
//   自动渗透测试 = 任务级 AI 模拟人工渗透（扫描完成/未启用POC扫描后对任务选中目标整体渗透）
//   代码审计构建POC = 先代码审计，AI 按命中规则生成 POC 验证
// 注意：case 用**协议值字面量**（控制器下发的 TriggerType 恒为中文，见 sessionIconKind / taskLevelGroupKey）。
// 不能写成 case t('AiAgent.Tag.VulnVerify')：那样只有中文环境能匹配上，切英文后本函数一律返回空。
const triggerLabel = (kind?: string): string => {
  switch (kind) {
    case '漏洞验证': return t('AiAgent.Tag.AiVerify')
    case '自动渗透测试': return t('AiAgent.Tag.AutoPentest')
    case '代码审计构建POC': return t('AiAgent.Tag.CaPoc')
    case 'SCA组件漏洞扫描': return t('AiAgent.Tag.ScaScan')
    default: return ''
  }
}

// 会话图标类型（2026-09-13）：按会话用途区分 SVG，便于在历史任务列表里一眼分辨
//   pentest = 任务级 AI 渗透（用户勾选「AI 渗透分析」后独有的会话，含 aitask- 伪漏洞）
//   verify  = 漏洞验证（单条漏洞真伪判定）
//   audit   = 代码审计构建 POC（代码审计粗筛/AI 验证链路）+ SCA 组件漏洞扫描（2026-10-25，同属审计族）
//   session = 其它（自由会话等，沿用聊天气泡）
const sessionIconKind = (t: any): 'pentest' | 'verify' | 'audit' | 'session' => {
  const tt = String(t?.TriggerType || '')
  const vh = String(t?.VulnHash || '')
  if (tt === '代码审计构建POC' || tt === 'SCA组件漏洞扫描') return 'audit'
  if (tt === '自动渗透测试' || vh.startsWith('aitask-')) return 'pentest'
  if (tt === '漏洞验证') return 'verify'
  return 'session'
}
// 同 triggerLabel：case 必须是协议值字面量（用 t('…') 只有中文环境匹配得上）
const triggerClass = (kind?: string): string => {
  switch (kind) {
    case '漏洞验证': return 'trg-verify'
    case '自动渗透测试': return 'trg-auto'
    case '代码审计构建POC': return 'trg-audit'
    case 'SCA组件漏洞扫描': return 'trg-audit'
    default: return ''
  }
}

// ===== 2026-09-10 事件内容通用折叠：大响应默认折叠为一行摘要，展开为可滚动链条 =====
const FOLD_LEN = 260    // 超过 260 字可折叠
const FOLD_LINES = 5    // 超过 5 行可折叠
const CHAIN_CAP = 65536 // 展开视图最大渲染 64KB（超出截断，防万行渲染卡顿）
const isFoldable = (ev: AiProgressEvent): boolean => {
  if (!ev.Content) return false
  return ev.Content.length > FOLD_LEN || ev.Content.split('\n').length > FOLD_LINES
}
const firstLine = (s: string): string => {
  const line = (s || '').split('\n').map(x => x.trim()).filter(Boolean)[0] || ''
  return line.length > 120 ? line.slice(0, 120) + '…' : line
}
const contentMeta = (s: string): string => {
  const lines = (s || '').split('\n').length
  return t('AiAgent.Report.LinesChars', { lines, chars: s.length })
}
const chainText = (s: string): string => {
  if (!s) return ''
  return s.length > CHAIN_CAP ? s.slice(0, CHAIN_CAP) + t('AiAgent.Report.Truncated', { n: s.length }) : s
}

const eventTag = (kind: string): string => {
  switch (kind) {
    case 'thought': return t('AiAgent.Event.Thought')
    case 'action': return t('AiAgent.Event.Action')
    case 'observation': return t('AiAgent.Page.Observation')
    case 'screenshot': return t('AiAgent.Event.Screenshot')
    case 'confirm_request': return t('AiAgent.Result.NeedConfirm')
    // 2026-09-16：'warn' 的文案由「高危提示」改为「警告」——现在有两类事件用它：
    // ①沙盒/权限拦截（禁止技能拦截、只读模式拦截）；②LLM 调用失败重试（见 llm_retry.go）。
    // 原文案只贴合①，用在②上会让人以为"重试是高危动作"。琥珀色保持不变（重试要显眼，用户据此决定切模型/停止）。
    case 'warn': return t('AiAgent.Level.Warn')
    case 'error': return t('AiAgent.Level.Error')
    case 'info': return t('AiAgent.Level.Tip')
    case 'user_hint': return t('AiAgent.Event.UserMessage')
    case 'prompt': return t('AiAgent.Event.Prompt')
    default: return kind
  }
}

// ===== 注入提示（2026-12-20，第三轮 T8-②）=====
// injection_observed 以 Type=info 送达（R6 只提示不拦截）；这里给它独立的标签/配色/图标，
// 否则在时间线里和普通提示长得一样，人工复核时找不到。
const isInjectionEvent = (ev: any): boolean => ev?.Type === 'info' && ev?.Kind === 'injection_observed'
const INJECTION_ICON = 'M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1zM12 8v4M12 16h.01'
const eventTagOf = (ev: any): string => isInjectionEvent(ev) ? t('AiAgent.Event.InjectionObserved') : eventTag(ev?.Type)
const eventIconOf = (ev: any): string => isInjectionEvent(ev) ? INJECTION_ICON : eventIcon(ev?.Type)
const eventTagClass = (ev: any): string => isInjectionEvent(ev) ? 'tag-injection' : 'tag-' + ev?.Type

// ===== 工具图标分类（2026-09-11 会话过程气泡美化）=====
// 按工具名前缀/关键字归类，模板据此渲染对应 SVG 图标（调用工具胶囊左侧）。
type ToolIconKind = 'http' | 'browser' | 'code' | 'finish' | 'search' | 'oob' | 'default'
const toolIconKind = (toolName: string): ToolIconKind => {
  const n = (toolName || '').toLowerCase()
  if (n.startsWith('http') || n.includes('request')) return 'http'
  if (n.startsWith('browser') || n.includes('navigate') || n.includes('screenshot') || n.includes('click')) return 'browser'
  if (n.includes('eval') || n.includes('exec') || n.includes('js') || n.includes('script') || n.includes('code')) return 'code'
  if (n === 'finish' || n.includes('finish')) return 'finish'
  if (n.includes('extract') || n.includes('regex') || n.includes('search') || n.includes('find')) return 'search'
  if (n.includes('oob') || n.includes('dnslog') || n.includes('interact')) return 'oob'
  return 'default'
}

// ===== 事件类型图标（单 path，胶囊/标签内联 SVG 用）=====
const EVENT_ICON: Record<string, string> = {
  thought: 'M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z',
  action: 'M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z',
  observation: 'M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z',
  screenshot: 'M23 19a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4l2-3h6l2 3h4a2 2 0 0 1 2 2zM12 17a4 4 0 1 0 0-8 4 4 0 0 0 0 8z',
  confirm_request: 'M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10zM9.1 9a3 3 0 0 1 5.8 1c0 2-3 2.5-3 4M12 17h.01',
  warn: 'M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0zM12 9v4M12 17h.01',
  error: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0M15 9l-6 6M9 9l6 6',
  user_hint: 'M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2M12 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8z',
  info: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0M12 16v-4M12 8h.01',
  prompt: 'M4 6h16M4 12h16M4 18h10',
}
const eventIcon = (t: string): string => EVENT_ICON[t] || EVENT_ICON.info

// ===== action 事件实际调用内容（2026-09-11 修复：Content 是"调用工具 xxx"，真正参数在 Args）=====
// 优先 Args（JSON 参数），pretty 缩进便于阅读；无 Args 回退 Content（去掉前缀）。
const actionText = (ev: AiProgressEvent): string => {
  const raw = (ev.Args || '').trim()
  if (!raw) return (ev.Content || '').replace(/^调用工具\s*/, '')
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}
// action 折叠态一行摘要：从参数 JSON 中提取 method/url/selector 等关键信息，比裸 JSON 首行有用。
// Args 为空时返回空（Content 恒为"调用工具 xxx"，与胶囊重复，不展示）。
const argPreviewText = (ev: AiProgressEvent): string => {
  const raw = (ev.Args || '').trim()
  if (!raw) return ''
  try {
    const o: any = JSON.parse(raw)
    const parts: string[] = []
    if (o.method) parts.push(String(o.method).toUpperCase())
    if (o.url) parts.push(String(o.url))
    else if (o.selector) parts.push(String(o.selector))
    else if (o.host) parts.push(String(o.host))
    if (parts.length) return parts.join(' ')
  } catch { /* 非 JSON，走首行 */ }
  const line = raw.split('\n').map(x => x.trim()).filter(Boolean)[0] || ''
  return line.length > 110 ? line.slice(0, 110) + '…' : line
}
// URL 摘要（去掉协议与超长路径，胶囊旁展示）
const shortUrl = (u: string): string => {
  const s = (u || '').replace(/^https?:\/\//, '')
  return s.length > 64 ? s.slice(0, 64) + '…' : s
}

const truncate = (s: string, n: number): string => {
  if (!s) return ''
  if (s.length <= n) return s
  return s.slice(0, n) + '…'
}

// ===== 上下文长度治理（2026-09-04：避免长会话一次性渲染上万个 DOM 节点导致卡死） =====
const MAX_RENDER_EVENTS = 2000    // 最多渲染最近 2000 条事件
const OBS_FOLD_THRESHOLD = 50     // 连续 observation 超过 50 条折叠
const OBS_CONTENT_LIMIT = 8192    // 单条 observation 内容超过 8KB 截断

// 已展开的折叠区间（key = 折叠区间起始的原始事件 index）
const expandedFolds = ref<Set<number>>(new Set())
// 已展开全文的长 observation（key = 事件原始 index）
const expandedContents = ref<Set<number>>(new Set())
// 已放大的截图（key = 事件原始 index）
const expandedShots = ref<Set<number>>(new Set())

interface RenderItem {
  type: 'event' | 'fold'
  ev: AiProgressEvent
  count: number
  index: number // 原始事件 index（用于展开/折叠/截断定位）
  // 事件来源侧（ai/system/human）与来源徽标文案：**在 computed 里算一次**，
  // 模板按它左右分栏 + 打标签（纯函数判定见 js/utils/aiEventOrigin.ts）
  origin: AiEventOrigin
}

const renderEvents = computed<RenderItem[]>(() => {
  const total = events.value.length
  // 事件过多：只保留最近 MAX_RENDER_EVENTS 条
  const src = total > MAX_RENDER_EVENTS ? events.value.slice(total - MAX_RENDER_EVENTS) : events.value
  const baseOffset = total > MAX_RENDER_EVENTS ? total - MAX_RENDER_EVENTS : 0

  const out: RenderItem[] = []
  let i = 0
  while (i < src.length) {
    const ev = src[i]
    const origIndex = baseOffset + i
    if (ev.Type === 'observation') {
      // 统计连续 observation 数量
      let j = i
      while (j < src.length && src[j].Type === 'observation') j++
      const run = j - i
      if (run > OBS_FOLD_THRESHOLD) {
        if (expandedFolds.value.has(origIndex)) {
          // 已展开：全部渲染
          for (let k = i; k < j; k++) {
            out.push({ type: 'event', ev: src[k], count: 0, index: baseOffset + k, origin: eventOrigin(src[k]) })
          }
        } else {
          // 折叠：首尾各保留一条 + 中间折叠行
          out.push({ type: 'event', ev: src[i], count: 0, index: origIndex, origin: eventOrigin(src[i]) })
          out.push({ type: 'fold', ev: src[i], count: run - 2, index: origIndex, origin: eventOrigin(src[i]) })
          out.push({ type: 'event', ev: src[j - 1], count: 0, index: baseOffset + j - 1, origin: eventOrigin(src[j - 1]) })
        }
        i = j
        continue
      }
    }
    out.push({ type: 'event', ev, count: 0, index: origIndex, origin: eventOrigin(ev) })
    i++
  }
  return out
})

// 因事件过多被截断掉的数量
const truncatedCount = computed(() => {
  const total = events.value.length
  return total > MAX_RENDER_EVENTS ? total - MAX_RENDER_EVENTS : 0
})

const isLongContent = (ev: AiProgressEvent): boolean => {
  return !!ev.Content && ev.Content.length > OBS_CONTENT_LIMIT
}
const truncateContent = (s: string): string => s.slice(0, OBS_CONTENT_LIMIT) + ' …'
const isContentExpanded = (index: number): boolean => expandedContents.value.has(index)
const expandContent = (index: number): void => {
  const s = new Set(expandedContents.value)
  s.add(index)
  expandedContents.value = s
}
// 2026-09-05：thought 折叠支持——收起即从展开集合移除（回到一行摘要）
const collapseContent = (index: number): void => {
  const s = new Set(expandedContents.value)
  s.delete(index)
  expandedContents.value = s
}
// 2026-09-05：thought 完成后的一行摘要（取首行非空内容，超长省略）
const thoughtSummary = (s: string): string => {
  const line = (s || '').split('\n').map(x => x.trim()).filter(Boolean)[0] || ''
  return line.length > 72 ? line.slice(0, 72) + '…' : line
}
// 2026-09-05 流式打字机状态：当前会话正在输出的 AI 思考增量（仅选中任务时收到）
const liveDelta = ref<{ sessionId: string; text: string }>({ sessionId: '', text: '' })
// 2026-09-10 思考中渲染：默认单行快速打印（同行滚动），点击展开为链条视图
const liveExpanded = ref(false)
const liveTextRef = ref<HTMLElement | null>(null)
// 2026-09-16 流停顿看门狗：打字机长时间收不到增量时**隐藏气泡**。
// 为什么需要：气泡带闪烁光标，本身就是"还在输出"的视觉承诺。若流中断/模型卡住而没有终态事件，
// 光标会一直闪——用户看到的正是"打几个字然后就没有了"（其实是停住不动）。
// 与其骗用户"还在忙"，不如收起气泡（会话状态由状态徽标表达）。
const LIVE_STALL_MS = 90000
let liveStallTimer: ReturnType<typeof setTimeout> | null = null
const armLiveStall = (): void => {
  if (liveStallTimer) clearTimeout(liveStallTimer)
  liveStallTimer = setTimeout(() => {
    liveStallTimer = null
    liveDelta.value = { sessionId: '', text: '' }
    liveExpanded.value = false
  }, LIVE_STALL_MS)
}
const disarmLiveStall = (): void => {
  if (liveStallTimer) { clearTimeout(liveStallTimer); liveStallTimer = null }
}
// clearLiveDelta 清空临时打字气泡 + 解除看门狗（**统一入口**：散落各处的清空点
// 一旦漏解除，定时器会在气泡已空后再次触发，属于无害但会掩盖问题的噪声）
const clearLiveDelta = (): void => {
  disarmLiveStall()
  liveDelta.value = { sessionId: '', text: '' }
  liveExpanded.value = false
}

// ============================================================================
// 隐藏思考时的"仍在推理"提示（2026-09-17 新增）
// ============================================================================
// 用户实测反馈："我把思考过程关闭以后，整个会话过程里面就再也没有新的会话气泡显示了，
// 一直停留在「思考过程显示已关闭」那里"。
//
// 核查：这不是流断。AiAgent 侧 `streamReasoningCB` 只门控**思考增量**（`thought_delta`），
// 关掉后仍照常推工具调用/观察结果/正式回答；但推理模型的 `reply.Content` 常为空
// （内容都在 reasoning 字段里），于是"纯思考阶段"确实**一个可见气泡都没有**。
// 界面必须说清这件事，否则用户无法区分"AI 在思考"与"界面/链路卡死"。
//
// 判据：① 用户把思考显示关了；② 当前会话仍在运行（终态会话不会有新事件，属正常）；
//       ③ 距最后一条事件已静默一段时间。静默超过阈值转警告色并提示可恢复显示。
const reasoningDisplayOff = computed<boolean>(() => reasoningDisplayOn.value === false)
const sessionRunning = computed<boolean>(() => {
  const st = String(currentTask.value?.Status || '').toLowerCase()
  return st === 'running' || st === 'queued'
})
/** 最后一条事件到达时刻（用于"已静默 Ns"；会话切换/回放时重置） */
const lastEventAt = ref<number>(Date.now())
/** 每秒递增的时钟（只在提示可见时走，避免无谓的每秒重渲染） */
const nowTick = ref<number>(Date.now())
const hiddenReasoningHint = computed<{ text: string; level: 'info' | 'warn' } | null>(() => {
  if (!reasoningDisplayOff.value || !sessionRunning.value) return null
  const seconds = Math.max(0, Math.round((nowTick.value - lastEventAt.value) / 1000))
  return reasoningSilentHint(seconds)
})
let hintTimer: ReturnType<typeof setInterval> | null = null
watch(hiddenReasoningHint, (h) => {
  if (h && !hintTimer) {
    hintTimer = setInterval(() => { nowTick.value = Date.now() }, 1000)
  } else if (!h && hintTimer) {
    clearInterval(hintTimer)
    hintTimer = null
  }
})

// 2026-09-10 节点状态条折叠开关：折叠后整条不渲染（不占任何空间）
const nodeBarVisible = ref(true)
// 2026-09-10 内容区 tab：stream=会话过程（铺满窗口宽） report=任务报告（铺满窗口宽）
const contentTab = ref<'stream' | 'report'>('stream')

// 2026-09-16：切回「会话过程」时补一次跟随。
// 容器是 v-show 隐藏的：隐藏期间没有滚动盒（clientHeight/scrollHeight 均为 0），
// 期间到达的事件（尤其思考增量）无法被 scrollToBottom 定位，切回来会停在旧位置/顶部。
// 仅贴底状态才补滚——用户主动上翻的场景不该被这一下拽回底部。
watch(contentTab, (t) => {
  if (t === 'stream') scrollToBottom()
})

// 2026-09-17：切到「工作流日志」页签时，若当前是上级节点作用域且还没加载过，就地补拉。
// 为什么不在选中节点时同步拉：用户可能只是展开折叠看看，未必马上要看工作流；
// 点开页签才是明确意图（此时才值得发 N 条 GetAiHistory）。
watch(activeTab, (t) => {
  if (t === 'workflowLog' && isParentScope.value && !scopeWorkflows.value.length) void loadScopeWorkflows()
})

// 思考气泡展开/收起（与长内容展开共用 expandedContents 集合）
const toggleThought = (index: number): void => {
  if (expandedContents.value.has(index)) collapseContent(index)
  else expandContent(index)
}

// 2026-09-12 复制气泡内容（展开态内容为纯文本，直接复制原文；不再点一下就折叠）
const copyBubble = async (text: string): Promise<void> => {
  const s = text || ''
  if (!s) return
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(s)
    } else {
      // 降级：textarea + execCommand（旧内核/无权限场景）
      const ta = document.createElement('textarea')
      ta.value = s
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      document.body.removeChild(ta)
    }
    $alert.success(t('common.copied'), t('AiAgent.Page.CopiedToClipboard'), 1800)
  } catch (e: any) {
    $alert.error(t('common.copyFailed'), String(e?.message || e))
  }
}

// 2026-09-10 单行打字机：增量到达时把单行容器横向滚到最右（同行快速打印效果）
const scrollLiveToEdge = (): void => {
  nextTick(() => {
    const el = liveTextRef.value
    if (el) el.scrollLeft = el.scrollWidth
  })
}
const toggleFold = (index: number): void => {
  const s = new Set(expandedFolds.value)
  if (s.has(index)) s.delete(index)
  else s.add(index)
  expandedFolds.value = s
}
const isShotExpanded = (index: number): boolean => expandedShots.value.has(index)
const toggleShot = (index: number): void => {
  const s = new Set(expandedShots.value)
  if (s.has(index)) s.delete(index)
  else s.add(index)
  expandedShots.value = s
}

const resetStreamGovernance = (): void => {
  expandedFolds.value = new Set()
  expandedContents.value = new Set()
  expandedShots.value = new Set()
}

// 简易 Markdown 渲染：标题/段落/列表/代码块/行内代码/加粗（避免引入 marked 依赖）
const renderMd = (md: string): string => {
  if (!md) return ''
  const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
  const lines = md.split(/\r?\n/)
  const out: string[] = []
  let inCode = false
  let inList = false
  for (const raw of lines) {
    const line = raw
    if (line.startsWith('```')) {
      if (inCode) { out.push('</code></pre>'); inCode = false }
      else { out.push('<pre class="ai-md-code"><code>'); inCode = true }
      continue
    }
    if (inCode) { out.push(esc(line)); continue }
    if (/^#{1,6}\s+/.test(line)) {
      if (inList) { out.push('</ul>'); inList = false }
      const m = line.match(/^(#{1,6})\s+(.*)$/)!
      out.push(`<h${m[1].length}>${inlineFormat(esc(m[2]))}</h${m[1].length}>`)
      continue
    }
    if (/^[-*]\s+/.test(line)) {
      if (!inList) { out.push('<ul>'); inList = true }
      out.push(`<li>${inlineFormat(esc(line.replace(/^[-*]\s+/, '')))}</li>`)
      continue
    }
    if (line.trim() === '') {
      if (inList) { out.push('</ul>'); inList = false }
      continue
    }
    if (inList) { out.push('</ul>'); inList = false }
    out.push(`<p>${inlineFormat(esc(line))}</p>`)
  }
  if (inList) out.push('</ul>')
  if (inCode) out.push('</code></pre>')
  return out.join('\n')
}

const inlineFormat = (s: string): string => {
  return s
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
}

// ===== 任务操作 =====
// window.api 用可选链：纯浏览器 dev（无 Electron preload）下 window.api 不存在，
// 裸调用会在 mounted 抛异常打断首次渲染调度（详见 2026-09-26 修复记录）。
// 2026-12-19：任务聚焦副本（收窄状态）把 TaskIde 下推给控制器过滤。
// 此前聚焦副本也取全局最新 50 条再本地过滤——某任务的会话排在全局第 50 名之后时，任务列表
// 右键「查看 AI 渗透历史」打开就是「无会话」（联调实锤：另一任务产生 70+ 条队列会话后，
// 相邻任务的历史全部看不到）。回包带 TaskIde 回显，只认与本次请求一致的回包（见
// handleTaskListResult）；旧版控制器不回显该字段时回退为「接受回包 + 本地过滤」。
let lastTaskListTaskIde = ''
const loadTaskList = (): void => {
  const taskIde = focusFilterOn.value ? String(props.focusTaskIde || '').trim() : ''
  lastTaskListTaskIde = taskIde
  window.api?.TcpSend('MainGui', 'GetAiTaskList', '', '',
    JSON.stringify({ CommandA: 'GetAiTaskList', Data: { Page: 1, PageSize: 50, TaskIde: taskIde } }))?.catch(() => {})
}
// 「显示全部会话」开关切换 = 过滤口径变化，按新口径重拉（收窄=按任务过滤；全部=全局分页）
watch(focusFilterOn, () => { loadTaskList() })

// 2026-09-10 修复：AI 渗透面板在 App.vue 用 v-show 常驻挂载，loadTaskList 只在 GUI 启动时执行一次，
// 此后新 AI 会话到达（AiAgentProgress/Result）从不刷新列表 → 历史任务一直显示旧数据甚至空白，
// 只有手动点 ⟳ / 删除 / 重命名后才重拉。新增节流刷新（2s 内合并为一次请求，防会话风暴刷请求）。
let lastTaskListRefreshAt = 0
let taskListRefreshTimer: ReturnType<typeof setTimeout> | null = null
const refreshTaskListThrottled = (): void => {
  const now = Date.now()
  if (now - lastTaskListRefreshAt >= 2000) {
    lastTaskListRefreshAt = now
    loadTaskList()
    return
  }
  if (taskListRefreshTimer) return // 已有待执行的延迟刷新
  taskListRefreshTimer = setTimeout(() => {
    taskListRefreshTimer = null
    lastTaskListRefreshAt = Date.now()
    loadTaskList()
  }, 2000)
}

// ===== 2026-09-11 任务历史列表宽度拖拽调节 =====
// 基准为 AI 面板自身容器（grid 第 1 列宽），与最左侧功能树菜单无关；
// 拖动范围 200~700px 且不超容器 70%；宽度 localStorage 持久化，重启恢复。
const panelEl = ref<HTMLElement | null>(null) // 根容器（拖拽宽度以 AI 面板自身为基准，不受功能树影响）
const taskListWidth = ref<number>(parseInt(localStorage.getItem('tss.aiTaskListWidth') || '300', 10) || 300)
let resizeActive = false
const onResizeMove = (e: MouseEvent): void => {
  if (!resizeActive || !panelEl.value) return
  const rect = panelEl.value.getBoundingClientRect()
  const max = Math.max(220, Math.min(700, Math.floor(rect.width * 0.7)))
  const w = Math.max(200, Math.min(max, Math.floor(e.clientX - rect.left)))
  taskListWidth.value = w
}
const onResizeUp = (): void => {
  if (!resizeActive) return
  resizeActive = false
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  localStorage.setItem('tss.aiTaskListWidth', String(taskListWidth.value))
  window.removeEventListener('mousemove', onResizeMove)
  window.removeEventListener('mouseup', onResizeUp)
}
const startResize = (): void => {
  resizeActive = true
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none' // 拖动中禁选文本
  window.addEventListener('mousemove', onResizeMove)
  window.addEventListener('mouseup', onResizeUp)
}
onUnmounted(() => { // 组件销毁兜底（拖动中切走 tab）
  window.removeEventListener('mousemove', onResizeMove)
  window.removeEventListener('mouseup', onResizeUp)
})

const loadConfig = (): void => {
  // 拉 AI 配置（提示词组/技能库/工具目录）
  window.api?.TcpSend('MainGui', 'GetAiAgentConfig', '', '',
    JSON.stringify({ CommandA: 'GetAiAgentConfig', Data: {} }))?.catch(() => {})
  // 拉在线节点（控制器 GetGuiConfig 命令会回 GetSetConfig，载荷里 UUIDConf.GuiConfig.AiAgentArr
  // 即在线 AiAgent 列表；先前只发 GetAiAgentConfig 不含节点，导致 GUI 重启后或扫描节点
  // 动态上下线时 AI 面板「无可用 AiAgent」一直不更新，刷新按钮也无效）
  window.api?.TcpSend('MainGui', 'GetGuiConfig', '', '',
    JSON.stringify({ CommandA: 'GetGuiConfig', Data: {} }))?.catch(() => {})
}

// 2026-09-02 修复：仅拉在线节点（GetGuiConfig → GetSetConfig），比 loadConfig 更轻，
// 专给"点击 AI 渗透代理菜单"这种只需要刷节点列表的场景。
const refreshOnlineAgents = (): void => {
  window.api?.TcpSend('MainGui', 'GetGuiConfig', '', '',
    JSON.stringify({ CommandA: 'GetGuiConfig', Data: {} }))?.catch(() => {})
}

// 2026-09-05：开关会话流式推送（GUI 选中任务才开，省 TCP 带宽）
const sendStreamCtrl = (sessionId: string, enabled: boolean): void => {
  window.api?.TcpSend('MainGui', 'aiStreamCtrl', '', '',
    JSON.stringify({ CommandA: 'aiStreamCtrl', Data: { SessionId: sessionId, Enabled: enabled } }))?.catch(() => {})
}

// 2026-09-05：从控制器文件拉取会话完整历史（事件流 jsonl + 终态报告 result.json）
const fetchAiHistory = (sessionId: string): void => {
  const t = currentTask.value
  if (!t) return
  window.api?.TcpSend('MainGui', 'GetAiHistory', '', '',
    JSON.stringify({ CommandA: 'GetAiHistory', Data: { TaskIde: t.TaskIde || '', SessionId: sessionId } }))?.catch(() => {})
}

// 2026-09-12：TCP 重连后重新登记当前会话的观看关系并回放事件。
// 控制器侧观看登记按连接生命周期维护，断线即清理；若重连后不重发 aiStreamCtrl，
// 该会话的实时事件与流式打字机在重连后会静默停摆，必须切走再切回才恢复。
//
// 2026-09-22：改走公开 API onStatusChange（回调第 1 个参数就是状态对象）。
// 此前直接 on('__TcpStatus__') 并按 6 参布局取第 6 个参数，与 tcpBus 声明的
// `(status) => void` 契约不一致（见 CLAUDE.md 3.270 的内部频道参数契约修复）。
const onTcpStatusForStream = (status: { connected?: boolean } | null): void => {
  if (!status || typeof status !== 'object' || status.connected !== true) return
  if (!currentSessionId.value) return
  sendStreamCtrl(currentSessionId.value, true)
  fetchAiHistory(currentSessionId.value)
}

// 2026-09-12：是否处于"等待新触发会话首帧"状态。
// 用户主动点选会话后置 false——此时即使收到其它会话（含自己刚发起、已切走）的事件，
// 也只刷新列表、不再自动切换，避免把用户从当前选中的会话拽走。
const pendingAutoSelect = ref(false)

const selectTask = (t: AiTaskRecord): void => {
  pendingAutoSelect.value = false
  // 旧会话停止流式推送（新会话开启）——未选中即不推送，避免占用 TCP 带宽
  if (currentSessionId.value && currentSessionId.value !== t.SessionId) {
    sendStreamCtrl(currentSessionId.value, false)
  }
  currentSessionId.value = t.SessionId
  currentTask.value = { ...t }
  // 会话作用域（2026-09-17）：选中具体会话时切回单会话工作流视图
  flowScope.value = { kind: 'session', key: t.SessionId, title: sessionName(t) }
  scopeWorkflows.value = []
  scopeLoading.value = null
  scopeLoadToken++ // 让在途的上级作用域批量拉取作废（否则会覆盖成上个作用域的会话列表）
  events.value = []
  sessionStats.value = null // 切换会话：清空统计，避免展示上一个会话的旧数据（2026-09-14）
  lastEventAt.value = Date.now() // 换会话：静默计时从头开始（否则新会话一进来就显示t('AiAgent.Page.SilentLong')）
  clearLiveDelta()
  resetStreamGovernance()
  expandGroupOf(t) // 2026-09-10：选中会话时确保所属任务分组已展开
  // 2026-09-16：换会话回到"贴底跟随"初始态——否则会把上一个会话"用户已上翻"的暂停状态
  // 带到新会话：历史回放定位到底部后，后续实时事件不再跟随（表现为新的打字机看不到）
  streamPinned.value = true
  sendStreamCtrl(t.SessionId, true)
  // 2026-09-05：详情改从控制器文件拉取（GetAiHistory = LoadHistory 读 events.jsonl + result.json）
  fetchAiHistory(t.SessionId)
}

const stopCurrent = (): void => {
  if (!currentSessionId.value) return
  // 文案说明"两阶段停止"（2026-09-16）：首次点击**优雅停止**（等当前在途请求跑完，
  // 随后由 AI 生成任务报告），再次点击才强制中断。不说明的话用户会以为按钮失灵
  // （尤其请求很慢时），或不知道还能再点一次立即停。
  void $alert.confirm(t('AiAgent.Page.TerminateTask'),
    t('AiAgent.Confirm.TerminateTask') + NL2 + NL2 +
    t('AiAgent.Confirm.GracefulStop') + NL2 +
    t('AiAgent.Page.TerminateAgainHint')).then((ok) => {
    if (!ok) return
    window.api?.TcpSend('MainGui', 'AiStopTask', '', '',
      JSON.stringify({ CommandA: 'AiStopTask', Data: { SessionId: currentSessionId.value, Reason: t('AiAgent.Page.TerminatedByUser') } }))?.catch(() => {})
  })
}

// ===== 事件处理 =====
// 控制器回包统一为 {CommandA, TaskIde, Data:<业务结果>}，data 是 tcpBus 回调最后一个参数
// （TCP body 原始 Buffer/Uint8Array），必须先 parseData 再取 .Data（2026-08-30 修复面板解码缺失）
const unwrapAiPayload = (data: any): any => {
  const body = tcpBus.parseData(data)
  return body?.Data ?? null
}

const handleProgress = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'AiAgentProgress' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  // 流量流水（2027-01-02）：不是会话事件，不进气泡流 / 历史；交给流量监控总线（tab 没打开时也要收）
  if (d.Type === 'traffic') {
    if (Array.isArray(d.Traffic)) pushTraffic(d.SessionId || '', d.TaskIde || '', d.Traffic)
    return
  }
  const ev: AiProgressEvent = {
    SessionId: d.SessionId || '',
    Seq: d.Seq || 0,
    Type: d.Type || 'info',
    Content: d.Content || '',
    Tool: d.Tool || '',
    Args: d.Args || '',
    Url: d.Url || '',
    ScreenshotBase64: d.ScreenshotBase64 || '',
    PendingActionId: d.PendingActionId || '',
    RiskScore: d.RiskScore || 0,   // 2026-12-20：风险分弹窗（与历史映射必须一致）
    RiskReasons: Array.isArray(d.RiskReasons) ? d.RiskReasons : [],
    Options: Array.isArray(d.Options) ? d.Options : undefined,   // 2026-12-27：方案弹窗（与历史映射必须一致）
    CreateTime: d.CreateTime || '',
    TaskIde: d.TaskIde || '',
    VulnHash: d.VulnHash || '',
    Kind: d.Kind || '',   // 2026-09-16：漏了这行t('AiAgent.Page.BuildPoc')标签就永远不出现（实时通道）
    Ref: d.Ref || ''      // 2026-09-17：里程碑/工具调用的关联身份（发现 Id），漏了导图无法按漏洞分支归组
  }
  // 2026-09-05 流式：thought_delta 增量只追加到打字机气泡（不进事件流、不落盘历史）
  if (ev.Type === 'thought_delta') {
    if (ev.SessionId !== currentSessionId.value) return
    liveDelta.value = { sessionId: ev.SessionId, text: liveDelta.value.text + (ev.Content || '') }
    armLiveStall() // 有增量就续期（停顿看门狗）
    if (!liveExpanded.value) scrollLiveToEdge() // 2026-09-10：单行模式横向滚到最右（同行快速打印）
    scrollToBottom()
    return
  }
  if (ev.SessionId !== currentSessionId.value) {
    // 不在当前选中会话：仅当"等待新触发会话首帧"或"当前未选中任何会话"时自动切换过去，
    // 否则只刷新列表——用户主动切到别的会话后，不应被原会话的后续事件拽回（2026-09-12）。
    const match = taskList.value.find(t => t.SessionId === ev.SessionId)
    if (!match) {
      // 2026-09-10 修复：新会话不在历史列表中（列表仅启动时加载过一次）——
      // 此前直接 return 丢弃事件且永不刷新，导致"历史任务没有记录"；节流重拉列表
      refreshTaskListThrottled()
      return
    }
    // 任务聚焦副本（2026-09-23）：**别的任务**的会话事件绝不自动切换过去
    // （副本刚打开、列表/自动选中还没落定时的空窗期里，`!currentSessionId` 分支会把
    // 副本跳到无关任务的会话上，用户看到"点了 A 任务的历史，内容却是 B 任务的"）。
    // 只刷新列表，让过滤后的视图自己更新。
    if (focusFilterOn.value && String(match.TaskIde || '') !== String(props.focusTaskIde || '')) {
      refreshTaskListThrottled()
      return
    }
    if (pendingAutoSelect.value || !currentSessionId.value) {
      selectTask(match)
    } else {
      refreshTaskListThrottled()
      return
    }
  }
  // 临时打字气泡的**清除时机**（2026-09-16 修正）：
  // 用户期望的是"实时思考过程过来时先显示在**临时**气泡里，这一步思考结束后就不再显示
  // 在会话里"。原实现只在 `thought` 到达时清，于是：
  //   - 模型**直接调工具**（无正式回答文本）时 thought 永不到达 → 气泡一直挂着上一轮的思考残句
  //     （表现为"打几个字然后就没有了"，其实是气泡停住不动）；
  //   - 步骤边界（动作/观察/结束/报错）不清理 → 气泡内容与当前步骤已不对应。
  // 现按"**步骤结束就收**"处理：任何非增量事件都视为当前步骤的边界。
  //
  // 为什么用白名单式枚举而不是"非 thought_delta 就清"：`user_hint`/`info` 这类事件
  // 只表示"用户说了话/系统提示"，不代表 AI 的思考步骤结束，清掉会让正在打印的文字突然消失。
  if (ev.Type === 'thought' || ev.Type === 'action' || ev.Type === 'observation' ||
      ev.Type === 'error' || ev.Type === 'warn' ||
      ev.Type === 'screenshot' || ev.Type === 'confirm_request') {
    clearLiveDelta()
  }
  // 记录"最后一条事件"时刻：隐藏思考时事件流靠它算"已静默 Ns"（见 hiddenReasoningHint）
  lastEventAt.value = Date.now()
  insertEventOrdered(ev)
  if (ev.Type === 'confirm_request') {
    confirmDialog.value = {
      visible: true,
      sessionId: ev.SessionId,
      pendingId: ev.PendingActionId,
      tool: ev.Tool || '',
      url: ev.Url || '',
      args: ev.Args || '',
      riskScore: ev.RiskScore || 0,
      riskReasons: Array.isArray(ev.RiskReasons) ? ev.RiskReasons : [],
      options: Array.isArray(ev.Options) ? ev.Options : [],
      // 方案弹窗默认选中推荐方案；没标推荐则选第一个
      choice: Math.max(0, (ev.Options || []).findIndex((o: AiPlanOption) => o.Recommended))
    }
  }
  scrollToBottom()
}

const handleResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'AiAgentResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  if (d.SessionId !== currentSessionId.value) {
    // 2026-09-10：非当前查看会话的终态到达（手动触发的其他会话/后台自动渗透完成）——
    // 列表状态徽标需要更新，节流重拉；此前直接 return 导致历史任务状态永远停在 running
    refreshTaskListThrottled()
    return
  }
  // 2026-09-05：TCP 只带终态摘要（控制器已把完整结果落盘文件）；
  // 此处仅合并摘要字段，完整报告/证据/HTTP 交互/审计发现经 GetAiHistory 从控制器文件拉取
  currentTask.value = {
    ...(currentTask.value || {} as AiTaskRecord),
    SessionId: d.SessionId,
    TaskIde: d.TaskIde || (currentTask.value?.TaskIde ?? ''),
    Status: d.Status || 'done',
    Conclusion: d.Conclusion || '',
    RiskConfirmed: !!d.RiskConfirmed,
    SessionTitle: d.SessionTitle || (currentTask.value?.SessionTitle || ''), // 2026-09-11 AI 总结会话名即时并入列表
    TokenUsage: d.TokenUsage || 0,
    FinishTime: d.FinishTime || '',
    ErrorMsg: d.ErrorMsg || ''
  }
  // 同步到列表
  const idx = taskList.value.findIndex(t => t.SessionId === d.SessionId)
  if (idx >= 0) taskList.value[idx] = { ...taskList.value[idx], ...currentTask.value }
  // 2026-09-16 去掉「AI 任务完成」弹窗（用户要求）：会话终态在本面板已有充分表达——
  // 状态徽标（列表 + 会话头）、结论/报告视图、以及紧随其后的 GetAiHistory 事件流回放。
  // 再弹一个全局提示只会在用户可能没看这个面板时打断操作，属重复告知。
  // 结果已存控制器文件：直接从控制器拉取完整报告/事件流渲染
  clearLiveDelta()
  fetchAiHistory(d.SessionId)
}

// 2026-09-05：GetAiHistory 回包（控制器文件读回的事件流 + 终态报告）
const handleHistoryResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'GetAiHistoryResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d || d.sessionId !== currentSessionId.value) return
  // 事件流整体替换（文件为权威历史，含完整 thought；delta 不落盘无需回放）
  // 2026-09-15：经 normalizeHistoryEvents 按 Seq 排序并丢弃坏记录——文件本应有序，
  // 但容忍截断/手工编辑；同时保证与实时通道的 insertEventOrdered 使用同一序号语义。
  events.value = normalizeHistoryEvents(d.events).map((x: any) => ({
    SessionId: x.SessionId || '', Seq: x.Seq || 0, Type: x.Type || 'info',
    Content: x.Content || '', Tool: x.Tool || '', Args: x.Args || '',
    Url: x.Url || '', ScreenshotBase64: x.ScreenshotBase64 || '',
    PendingActionId: x.PendingActionId || '', CreateTime: x.CreateTime || '',
    RiskScore: x.RiskScore || 0,   // 2026-12-20：与实时映射必须一致
    RiskReasons: Array.isArray(x.RiskReasons) ? x.RiskReasons : [],
    Options: Array.isArray(x.Options) ? x.Options : undefined,   // 2026-12-27：与实时映射必须一致
    TaskIde: x.TaskIde || '', VulnHash: x.VulnHash || '',
    Kind: x.Kind || '',   // 2026-09-16：与实时映射必须一致，否则回看时标签会变回「调用工具」
    Ref: x.Ref || ''      // 2026-09-17：与实时映射必须一致，否则回看时思维导图缺分支
  }))
  clearLiveDelta()
  const r = d.result
  if (r && currentTask.value) {
    currentTask.value = {
      ...currentTask.value,
      Status: currentTask.value.Status || r.Status || 'done',
      Conclusion: r.Conclusion || currentTask.value.Conclusion || '',
      RiskConfirmed: currentTask.value.RiskConfirmed || !!r.RiskConfirmed,
      Evidence: r.Evidence || '',
      ReportMarkdown: r.ReportMarkdown || '',
      TokenUsage: r.TokenUsage || currentTask.value.TokenUsage || 0,
      FinishTime: r.FinishTime || '',
      ErrorMsg: r.ErrorMsg || '',
      StepsJson: r.StepsJson || '',
      HttpExchanges: (Array.isArray(r.HttpExchanges) && r.HttpExchanges.length) ? r.HttpExchanges : (currentTask.value.HttpExchanges || []),
      AuditFindings: (Array.isArray(r.AuditFindings) && r.AuditFindings.length) ? r.AuditFindings : (currentTask.value.AuditFindings || [])
    }
    // 同步到列表
    const idx = taskList.value.findIndex(t => t.SessionId === d.sessionId)
    if (idx >= 0) taskList.value[idx] = { ...taskList.value[idx], ...currentTask.value }
  }
  resetStreamGovernance()
  // 回放历史：定位到最新事件（沿用既有体验）；force 跳过"贴底跟随"判定，
  // 因为刚切会话时滚动位置来自上一个会话，判定结果没有意义
  streamPinned.value = true
  scrollToBottom(true)
}

// AiTaskError 处理（2026-09-16 按「有没有会话」分流，用户要求不再到处弹窗）
//
// 该通道有三种来源，**必须区分对待**：
//  1. **会话终态失败**（`SessionId` 非空）：AiAgent 跑完/熔断/超时后控制器补发一条
//     （dispatch/AiAgent.go）。此时**不弹窗**——失败原因已经在会话里表达了：
//     事件流末尾的失败原因气泡（`failureInfo`）、会话详情「失败原因」行、列表状态徽标。
//     用户原话："现在本身任务会话里面已经有失败的原因了"。
//  2. **任务下发失败**（`SessionId` 为空，如手动 AI 分析时 startAiTask 报错）：**会话根本没建起来**，
//     事件流/详情/徽标都无从显示，弹窗是唯一能告知用户的渠道 → 保留。
//  3. **自由会话创建失败**（`SessionId` 为空，dispatch/AiAdhoc.go）：同上，保留。
//
// 判据用 `SessionId` 是否为空，而不是任务 ID：任务下发失败时 TaskIde 是有值的（来自请求），
// 只有"会话确实存在过"才有 SessionId。用 SessionId 才能真正区分"有没有地方展示原因"。
const handleTaskError = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'AiTaskError' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  if (!shouldAlertOnTaskError(d)) {
    // 会话已存在：原因在会话里可见（事件流失败气泡 + 详情「失败原因」行），不再打断用户。
    // 仍刷新一次列表（节流），确保状态徽标及时变「失败」——补回弹窗原来的那点副作用。
    refreshTaskListThrottled()
    return
  }
  $alert.error(t('AiAgent.Page.AiTaskFailed'), d.ErrorMsg || t('common.unknownError'))
}

// ===== 任务级 AI 可观测性（2026-09-12）=====
// 任务勾选「AI 渗透分析」但任务级会话未启动（无在线节点/已有会话在执行/并发排队）时，
// 控制器主动推送 AiTaskLevelNotice；此处弹提示并在面板顶部常驻提示条，替代此前的静默跳过。
const taskLevelNotices = ref<Record<string, any>>({})
const dismissedTaskLevelHints = ref<Record<string, boolean>>({})

const handleTaskLevelNotice = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'AiTaskLevelNotice' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  const taskIde = String(d.TaskIde || '')
  if (taskIde) {
    taskLevelNotices.value = { ...taskLevelNotices.value, [taskIde]: d }
    dismissedTaskLevelHints.value = { ...dismissedTaskLevelHints.value, [taskIde]: false }
  }
  $alert.warning(t('AiAgent.Page.AiPentestNotStarted'), d.Message || t('AiAgent.Page.TaskLevelNotStarted'))
}

// 当前选中任务的提示条：优先展示控制器推送的未启动原因；否则在「无任何任务级会话」时给兜底说明
const taskLevelHint = computed<{ kind: 'warn' | 'info'; text: string } | null>(() => {
  const taskIde = String((currentTask.value as any)?.TaskIde || '')
  if (!taskIde || dismissedTaskLevelHints.value[taskIde]) return null
  const n = taskLevelNotices.value[taskIde]
  if (n) return { kind: 'warn', text: String(n.Message || t('AiAgent.Page.TaskLevelNotStarted')) }
  const hasTaskLevelSession = taskList.value.some((t: any) =>
    String(t.TaskIde || '') === taskIde && String(t.VulnHash || '').startsWith('aitask-'))
  if (!hasTaskLevelSession) {
    return {
      kind: 'info',
      text: t('AiAgent.Empty.NoTaskLevelSession')
    }
  }
  return null
})

function dismissTaskLevelHint(): void {
  const taskIde = String((currentTask.value as any)?.TaskIde || '')
  if (taskIde) dismissedTaskLevelHints.value = { ...dismissedTaskLevelHints.value, [taskIde]: true }
}

const handleConfigResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'GetAiAgentConfigResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  aiConfig.value = d.AiConfig
  // 同步到 aiConfigBus 缓存，确保 saveAiConfig 的回填逻辑（基于 lastAiConfig）能正常工作
  cacheAiConfig(d.AiConfig)
  // 技能库只读展示标记（SkillFlags / CloudOnlySkills / SkillLangs，2026-10-11）
  // 必须由**回包结果层**单独缓存：它们不进 AiConfig（AiConfig 是双向载荷，会被保存回传落盘）
  cacheSkillMeta(d.SkillFlags, d.CloudOnlySkills, d.SkillLangs)
  // 提示词组只读展示标记（PromptGroupFlags / CloudOnlyPromptGroups / PromptGroupLangs，同技能库口径）
  cachePromptGroupMeta(d.PromptGroupFlags, d.CloudOnlyPromptGroups, d.PromptGroupLangs)
  // 字段名是 AgentTools（控制器 AiAgentConfigResult.AgentTools，与 aiConfigBus.fetchAiConfig 同源）
  if (d.AgentTools) cacheAgentTools(d.AgentTools)
  refreshAgentTools()
  // 注意：这里不能清空 onlineAgents —— 在线 AiAgent 列表只能来自 GetSetConfig 的
  // AiAgentArr（GetAiAgentConfigResult.Online 只含 UUID 没有节点详情），清空会导致顶栏下拉一直为空
}

const handleTaskListResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'GetAiTaskListResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  // 回包关联（2026-12-19）：控制器回显请求的 TaskIde；与本次请求口径不符的回包（开关切换前
  // 发出的旧请求迟到）直接丢弃，避免收窄视图被全局列表/别的任务列表覆盖。旧控制器无此字段
  // （undefined）时照旧接受。
  if (typeof d.TaskIde === 'string' && d.TaskIde !== lastTaskListTaskIde) return
  taskList.value = (d.Tasks || []) as AiTaskRecord[]
  autoSelectFocusSessionOnce()
}

/**
 * 任务聚焦副本的**一次性**自动选中（2026-09-23）。
 *
 * 用户从任务列表右键进来，期望"直接看到这个任务的 AI 会话内容"，而不是停在空白的右侧。
 * 取该任务**最近一条**会话（列表已按 CreateTime 倒序，取过滤结果的第一条）。
 *
 * 只做一次（`focusAutoSelected`）：之后列表每次刷新（会话进展/终态触发的节流重拉）都不再
 * 自动切换——否则用户手动点了别的会话，下一次列表刷新会把他拽回最近一条。
 * 该任务一条会话都没有时不选中（右侧保持空态；空态文案见模板），等会话产生后由
 * `handleProgress` 的"新会话首帧自动选中"路径接管。
 */
let focusAutoSelected = false
const autoSelectFocusSessionOnce = (): void => {
  if (!isTaskFocusCopy.value || focusAutoSelected) return
  const first = filterTasksByTaskIde(taskList.value, props.focusTaskIde)[0]
  if (!first) return
  focusAutoSelected = true
  selectTask(first)
}

const handleTaskDetailResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'GetAiTaskDetailResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  currentTask.value = d as AiTaskRecord
}

// 会话统计快照（2026-09-14）：聊天框统计按钮 → getAiSessionStats → 控制器转发给执行节点
// → AiAgent 计算回 aiSessionStats → 控制器扇出给观看该会话的 GUI（含本 GUI）。
const sessionStats = ref<any>(null)
const handleSessionStats = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'aiSessionStats' || !data) return
  const d = unwrapAiPayload(data)
  if (!d || !d.SessionId) return
  if (currentSessionId.value && d.SessionId !== currentSessionId.value) return // 只认当前会话
  sessionStats.value = d
}

// ===== 支线提问（2026-12-20）=====
// 对当前会话问一句 → GuiSideQuestion → 控制器 aiSideQuestionAsk → AiAgent 一次无工具补全 → 同名指令回包。
// 问答只留在面板内存里（按会话重置），不写会话事件流——它本来就不是主会话的一部分。
const sideQOpen = ref(false)
const sideQBusy = ref(false)
const sideQText = ref('')
const sideQa = ref<{ q: string; a: string; error?: boolean }[]>([])
const askSideQuestion = (): void => {
  const q = sideQText.value.trim()
  if (!q || sideQBusy.value || !currentSessionId.value) return
  sideQBusy.value = true
  sideQa.value.push({ q, a: '' })
  sideQText.value = ''
  window.api?.TcpSend('MainGui', 'GuiSideQuestion', '', '',
    JSON.stringify({ CommandA: 'GuiSideQuestion', Data: { SessionId: currentSessionId.value, Question: q } }))?.catch(() => { sideQBusy.value = false })
}
const handleSideQuestion = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'GuiSideQuestion' || !data) return
  const d = unwrapAiPayload(data)
  if (!d || !d.SessionId || d.SessionId !== currentSessionId.value) return
  sideQBusy.value = false
  // 回包原样带回问题，按"问题相同且未答"配对（同一会话同一时刻只回答一个问题，忙碌期间不能再问）
  const item = sideQa.value.find(entry => !entry.a && (!d.Question || entry.q === d.Question)) || { q: String(d.Question || ''), a: '' }
  if (d.Success) {
    item.a = String(d.Answer || '')
  } else {
    item.a = String(d.Message || '')
    item.error = true
  }
}
watch(currentSessionId, () => { sideQa.value = []; sideQBusy.value = false })

// 请求当前会话统计（聊天框统计按钮打开时调用）
const requestSessionStats = (): void => {
  if (!currentSessionId.value) return
  sessionStats.value = null // 置空：界面显示t('AiAgent.Page.Reading')，避免展示上一个会话的旧数据
  window.api?.TcpSend('MainGui', 'getAiSessionStats', '', '',
    JSON.stringify({ CommandA: 'getAiSessionStats', Data: { sessionId: currentSessionId.value } }))?.catch(() => {})
}

// GetSetConfig 中同步 AiAgentArr。
// 控制器载荷结构是 GuiUUIDConf：Data.UUIDConf.GuiConfig.AiAgentArr（service/api-setting.go
// GetGuiConfigUUIDInfo 组装，GuiUUIDConf 内嵌 UUIDConf(GuiConfigUUIDInfo)→GuiConfig），
// 不是 Data 顶层——此前读顶层字段导致在线 AiAgent 下拉永远为空。
const handleSetConfig = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'GetSetConfig' || !data) return
  const d = unwrapAiPayload(data)
  const guiConf = d?.UUIDConf?.GuiConfig
  if (Array.isArray(guiConf?.AiAgentArr)) {
    onlineAgents.value = guiConf.AiAgentArr as AgentNode[]
  }
}

const handleConfigSaved = (): void => {
  // 保存成功后刷新配置快照（设置 tab 内嵌表单经 watch 自动同步新值）
  loadConfig()
}

// ===== 危险动作确认 =====
const approveConfirm = (): void => {
  if (!confirmDialog.value.sessionId) return
  const d = confirmDialog.value
  const isPlan = d.options.length > 0
  // 方案选择（2026-12-27）：IsPlan=true 让 AiAgent 走方案通道，Choice = 选中下标
  window.api?.TcpSend('MainGui', 'AiAgentConfirm', '', '',
    JSON.stringify({ CommandA: 'AiAgentConfirm', Data: {
      SessionId: d.sessionId,
      PendingActionId: d.pendingId,
      Approved: true,
      ...(isPlan ? { IsPlan: true, Choice: d.choice } : {})
    } }))?.catch(() => {})
  confirmDialog.value.visible = false
}

const rejectConfirm = (): void => {
  if (!confirmDialog.value.sessionId) return
  const d = confirmDialog.value
  const isPlan = d.options.length > 0
  window.api?.TcpSend('MainGui', 'AiAgentConfirm', '', '',
    JSON.stringify({ CommandA: 'AiAgentConfirm', Data: {
      SessionId: d.sessionId,
      PendingActionId: d.pendingId,
      Approved: false,
      ...(isPlan ? { IsPlan: true } : {})
    } }))?.catch(() => {})
  confirmDialog.value.visible = false
}

// ===== 工具函数：滚动到流底部（贴底跟随后，2026-09-16 改为"仅贴底时跟随"）=====
//
// 背景（用户实测）：开启思考模式后想上翻回看历史，刚拖上去就被拽回底部。
// 根因是滚动与内容**无条件**绑死：thought_delta 打字机增量每帧调用 scrollToBottom()，
// 而它无条件 `el.scrollTop = el.scrollHeight`——用户的手动滚动每帧都被下一帧覆盖。
// 思考模式让增量密集（正文打字机之外的思考流也在推），所以"开思考才明显"。
//
// 现改为聊天类界面通用的「贴底跟随」（sticky bottom）：
//   - 用户本来就在底部附近 → 继续自动跟随（保持原有体验，新事件照常滚到底）；
//   - 用户手动上翻离开底部 → **立即暂停**自动滚动，不再抢滚动条；
//   - 用户自己滚回底部（或点「回到底部」按钮）→ 恢复跟随。
// 阈值给 32px：亚像素滚动与行高余量，避免"差一两像素就判定成离开底部"导致跟随频繁失灵。
const STREAM_PIN_THRESHOLD = 32
const streamPinned = ref(true)

// 滚动容器（.ai-stream-body）滚动事件：仅用于判定是否还贴着底部
const onStreamScroll = (): void => {
  const el = streamRef.value?.querySelector('.ai-stream-body') as HTMLElement | null
  if (!el) return
  const distance = el.scrollHeight - el.scrollTop - el.clientHeight
  streamPinned.value = distance <= STREAM_PIN_THRESHOLD
}

// force=true 用于"换会话/回放历史"这类必须定位到底部的场景（否则沿用用户当前位置）
const scrollToBottom = (force = false): void => {
  if (!force && !streamPinned.value) return
  nextTick(() => {
    const el = streamRef.value?.querySelector('.ai-stream-body') as HTMLElement | null
    if (el) el.scrollTop = el.scrollHeight
  })
}

// 「回到底部」按钮：显式恢复跟随（先置贴底，再滚，避免被上面的判定拦下）
const jumpToBottom = (): void => {
  streamPinned.value = true
  scrollToBottom(true)
}

// ===== 外部触发接口：提供给 App.vue 用作"右键 AI 分析"入口切换面板 =====
const onExternalAnalyze = (e: Event): void => {
  const detail = (e as CustomEvent).detail || {}
  const { taskIde, vulnHash, question, agentUUID } = detail
  if (!taskIde || !vulnHash) return
  selectedAgent.value = agentUUID || ''
  // 等待本次触发的新会话首帧事件到达时自动选中（用户随后手动点选即解除）
  pendingAutoSelect.value = true
  const payload = {
    CommandA: 'AiAnalyzeVuln',
    Data: { TaskIde: taskIde, VulnHash: vulnHash, AgentUUID: agentUUID || '', Question: question || '' }
  }
  window.api?.TcpSend('MainGui', 'AiAnalyzeVuln', '', '', JSON.stringify(payload))?.catch(() => {})
}

// ===== HTTP 交互（报告重放联动，2026-08-29） =====
// 优先读结果里的 HttpExchanges 字段；历史记录（无该字段）从 StepsJson 解析
// （新格式 {"steps":[...],"httpExchanges":[...]}，旧格式为纯数组则忽略）
const httpExchanges = computed<any[]>(() => {
  const direct = currentTask.value?.HttpExchanges
  if (Array.isArray(direct) && direct.length) return direct
  const raw = currentTask.value?.StepsJson
  if (!raw) return []
  try {
    const obj = JSON.parse(raw)
    if (Array.isArray(obj?.httpExchanges)) return obj.httpExchanges
  } catch { /* 旧格式或坏数据，忽略 */ }
  return []
})

// ===== 报告正文内嵌数据包（2026-09-13）=====
// 报告「验证过程」里常有 http_request({"url":"...","method":"..."}) 这类调用行，
// 在其下方自动补一个「数据包」代码块（重放模块同款的请求行 + Host + 头 + 体 + 响应状态），
// 数据来自该会话的 HTTP 交互快照（HttpExchanges），按 URL 匹配。
const findExchangeByUrl = (raw: string): any | null => {
  const list = httpExchanges.value
  if (!list.length || !raw) return null
  let path = raw
  try { const u = new URL(raw); path = u.pathname + u.search } catch { /* 相对路径直接用 */ }
  return list.find((ex: any) => {
    const u = String(ex?.URL || '')
    return u === raw || u === path || (!!path && path !== '/' && u.endsWith(path))
  }) || null
}

const buildPacketBlock = (ex: any): string => {
  if (!ex) return ''
  let path = String(ex.URL || '')
  let host = String(ex.Host || '')
  try {
    const u = new URL(String(ex.URL))
    path = u.pathname + u.search
    host = host || u.host
  } catch { /* 已是路径 */ }
  const out: string[] = [`${String(ex.Method || 'GET').toUpperCase()} ${path || '/'} HTTP/1.1`]
  if (host) out.push(`Host: ${host}`)
  if (ex.HeadersText) out.push(String(ex.HeadersText).trim())
  if (ex.Body) { out.push(''); out.push(String(ex.Body)) }
  if (ex.StatusCode) {
    out.push('')
    out.push(`── 响应 HTTP ${ex.StatusCode}${ex.TimeMs ? `  ${ex.TimeMs}ms` : ''}`)
  }
  return out.join('\n')
}

// 报告 Markdown 预处理：紧跟 http_request({...}) 行插入数据包代码块（无匹配快照则不插）
const reportMarkdownAnnotated = computed<string>(() => {
  const md = String(currentTask.value?.ReportMarkdown || '')
  if (!md || !httpExchanges.value.length) return md
  const out: string[] = []
  for (const line of md.split(/\r?\n/)) {
    out.push(line)
    if (!/http_request\s*[({]/.test(line)) continue
    const m = line.match(/"url"\s*:\s*"([^"]+)"/)
    if (!m) continue
    const pkt = buildPacketBlock(findExchangeByUrl(m[1]))
    if (pkt) { out.push('', '```', pkt, '```', '') }
  }
  return out.join('\n')
})

// ===== 报告导出（2026-09-13）=====
// ===== 任务级合并报告（2026-09-13）=====
// 点击左侧第一层「扫描任务」的「合并报告」按钮：把该任务下**全部会话**的报告按会话顺序合并展示，
// 不改变会话选择状态；再次点击其它任务或「返回单会话」退出。
const mergedTaskIde = ref<string>('')
const mergedTaskName = ref<string>('')
const mergedMode = computed<boolean>(() => !!mergedTaskIde.value)
const mergedSessions = computed<any[]>(() => {
  const ide = mergedTaskIde.value
  if (!ide) return []
  return taskList.value.filter((t: any) => String(t.TaskIde || '') === ide)
})
const mergedReport = computed<string>(() => {
  const list = mergedSessions.value
  if (!list.length) return ''
  const out: string[] = [t('AiAgent.Report.MergedTitle'), '']
  out.push(t('AiAgent.Report.Task', { name: mergedTaskName.value || mergedTaskIde.value }))
  out.push(t('AiAgent.Report.SessionCount', { n: list.length }))
  out.push('')
  list.forEach((t: any, i: number) => {
    out.push('---', '')
    out.push(`## 会话 ${i + 1}：${t.DisplayName || t.SessionTitle || t.VulnName || t.SessionId || '-'}`)
    out.push('')
    const meta: string[] = []
    if (t.Status) meta.push(t('AiAgent.Report.Status', { v: t.Status }))
    if (t.TriggerType) meta.push(t('AiAgent.Report.Source', { v: t.TriggerType }))
    if (t.CreateTime) meta.push(t('AiAgent.Report.Created', { v: t.CreateTime }))
    if (meta.length) { out.push(meta.join('　')); out.push('') }
    if (t.Conclusion) { out.push(t('AiAgent.Report.Conclusion', { v: t.Conclusion })); out.push('') }
    if (t.Evidence) { out.push(t('AiAgent.Report.KeyEvidence')), out.push('```'), out.push(String(t.Evidence)), out.push('```'), out.push('') }
    if (t.ReportMarkdown) { out.push(String(t.ReportMarkdown)); out.push('') }
  })
  return out.join('\n')
})
const showMergedReport = (g: any): void => {
  mergedTaskIde.value = String(g?.key || '')
  mergedTaskName.value = String(g?.taskName || '')
  contentTab.value = 'report'
}
const exitMergedReport = (): void => { mergedTaskIde.value = ''; mergedTaskName.value = '' }

const reportMenu = ref<{ x: number; y: number } | null>(null)
const openReportMenu = (e: MouseEvent): void => {
  if (!currentTask.value && !mergedMode.value) return
  reportMenu.value = { x: e.clientX, y: e.clientY }
}
const closeReportMenu = (): void => { reportMenu.value = null }
const onDocClickCloseReportMenu = (): void => { if (reportMenu.value) closeReportMenu() }

const doExportReport = async (kind: ExportKind): Promise<void> => {
  // 合并模式导出合并报告；否则导出当前会话报告
  const target: any = mergedMode.value
    ? { SessionTitle: `${mergedTaskName.value || '任务'}合并报告`, ReportMarkdown: mergedReport.value, TaskIde: mergedTaskIde.value }
    : currentTask.value
  closeReportMenu()
  if (!target) return
  const res = await exportReport(kind, target, writeFileWithBackup)
  if (res.ok) $alert.success(t('AiAgent.Page.ExportOk'), t('AiAgent.Page.SavedTo') + (res.filePath || ''))
  else if (!res.canceled) $alert.error(t('AiAgent.Page.ExportFailed'), res.error || t('common.unknownError'))
}

// ===== 代码审计发现（五期 2026-08-29） =====// 优先读结果里的 AuditFindings 字段；历史记录从 StepsJson 包装对象 {"auditFindings":[...]} 解析
const auditFindings = computed<any[]>(() => {
  const direct = currentTask.value?.AuditFindings
  if (Array.isArray(direct) && direct.length) return direct
  const raw = currentTask.value?.StepsJson
  if (!raw) return []
  try {
    const obj = JSON.parse(raw)
    if (Array.isArray(obj?.auditFindings)) return obj.auditFindings
  } catch { /* 旧格式裸数组或坏数据，忽略 */ }
  return []
})

const auditLevelText = (lv: number): string => ({ 4: t('AiAgent.Level.Critical'), 3: t('AiAgent.Level.High'), 2: t('AiAgent.Level.Medium'), 1: t('AiAgent.Level.Low') } as Record<number, string>)[lv] || '-'
const auditStatusText = (st: string): string => {
  switch (st) {
    case 'confirmed': return t('AiAgent.Result.Confirmed')
    case 'false_positive': return t('AiAgent.Result.FalsePositive')
    case 'need_more_info': return t('AiAgent.Result.NeedMoreVerify')
    case 'pending': default: return t('AiAgent.Result.PendingVerify')
  }
}

// sendExchangeToReplay 把 AI 请求快照转成重放模块期望的数据包并发送（HttpReceivePacket 协议）
// 需要：Method / URL(路径) / Domain(host) / RequestHeadersRaw / RequestBody(base64) / TLS
const sendExchangeToReplay = (ex: any): void => {
  if (!ex?.URL) return
  let host = ex.Host || ''
  let path = ex.URL
  let isHttps = false
  try {
    const u = new URL(ex.URL)
    host = host || u.host
    path = u.pathname + u.search
    isHttps = u.protocol === 'https:'
  } catch { /* 已是路径形式，按 http 处理 */ }

  let bodyB64 = ''
  if (ex.Body) {
    try { bodyB64 = btoa(unescape(encodeURIComponent(ex.Body))) } catch { /* 非 Latin1 可编码内容忽略 */ }
  }

  eventBus.emit('newTask:sendToReplayHTTP', {
    Method: ex.Method || 'GET',
    URL: path,
    Domain: host,
    Proto: isHttps ? 'https' : 'http',
    TLS: isHttps ? 'https' : 'http',
    Title: currentTask.value?.VulnName || 'AI',
    RequestHeadersRaw: ex.HeadersText || '',
    RequestBody: bodyB64
  })
  // 通知 App.vue 切到重放模块 tab（tab 5）
  window.dispatchEvent(new CustomEvent('ai-goto-replay'))
}

// ===== 外部触发接口：批量 AI 分析（ScanResult 漏洞右键「AI 批量分析」入口） =====
// 控制器按漏洞等级从高到低组成优先级队列顺序下发（2026-08-29）
const onExternalBatchAnalyze = (e: Event): void => {
  const detail = (e as CustomEvent).detail || {}
  const { taskIde, vulnHashes, agentUUID } = detail
  if (!taskIde || !Array.isArray(vulnHashes) || vulnHashes.length === 0) return
  selectedAgent.value = agentUUID || ''
  // 批量同样等待首个新会话首帧自动选中
  pendingAutoSelect.value = true
  const payload = {
    CommandA: 'AiBatchAnalyzeVuln',
    Data: { TaskIde: taskIde, VulnHashes: vulnHashes, AgentUUID: agentUUID || '', Question: '' }
  }
  window.api?.TcpSend('MainGui', 'AiBatchAnalyzeVuln', '', '', JSON.stringify(payload))?.catch(() => {})
}

// 批量受理结果：toast 提示 + 刷新任务列表
// 2026-08-30 修复弹窗死循环：tcpBus.broadcast 是全量扇出，回调必须按 c2 过滤；
// 且 data 是最后一个参数（原始 Buffer/Uint8Array），需 unwrapAiPayload 解包出业务结果。
// 原写法 (msg) => msg?.Data 拿到的是 commStr1 字符串，Success 永远 falsy →
// 每条 TCP 消息都弹「批量任务受理失败」并 loadTaskList() → GetAiTaskListResult 回包再次触发 → 死循环。
const lastBatchToastKey = ref<string>('')
const lastBatchToastAt = ref<number>(0)
const handleBatchResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'AiBatchAnalyzeVulnResult' || !data) return
  const d = unwrapAiPayload(data) || {}
  // 构造去重 key：相同入队/跳过/失败计数的提示短时间内不重复弹
  const key = `${!!d.Success}|${d.Queued || 0}|${d.Skipped || 0}|${d.Failed || 0}`
  const now = Date.now()
  if (key === lastBatchToastKey.value && now - lastBatchToastAt.value < 3000) {
    // 3 秒内同结果只刷一次
    return
  }
  lastBatchToastKey.value = key
  lastBatchToastAt.value = now

  const queued = Number(d.Queued) || 0
  const skipped = Number(d.Skipped) || 0
  const failed = Number(d.Failed) || 0
  const message = String(d.Message || '').trim()

  if (d.Success && failed === 0) {
    // 全部成功：toast 提示（无失败项时不弹 error）
    $alert.success(t('AiAgent.Page.AiBatchAnalyze'), message || t('AiAgent.Alert.VulnsQueued', { n: queued }))
  } else if (d.Success && failed > 0 && queued === 0) {
    // 全部失败（如无可用 AiAgent）：用 info 不阻塞用户，避免弹窗关不了
    $alert.info(t('AiAgent.Page.AiBatchAnalyze'), message || t('AiAgent.Alert.NoAgentsFailed', { n: failed }))
  } else if (d.Success) {
    // 部分成功：用 warning 提示
    $alert.warning(t('AiAgent.Page.AiBatchAnalyze'), message || t('AiAgent.Alert.QueueSummary', { queued, skipped, failed }))
  } else {
    // 真正失败：error 弹窗
    $alert.error(t('AiAgent.Page.AiBatchAnalyze'), message || t('AiAgent.Page.BatchSubmitFailed'))
  }
  loadTaskList()
}

defineExpose({ onExternalAnalyze, onExternalBatchAnalyze })

let unsubs: Array<() => void> = []
onMounted(() => {
  // 通道订阅 —— replayHistory=false 防历史回放导致旧任务的事件流被打到当前任务
  unsubs.push(tcpBus.on('AiAgentProgress', handleProgress, false))
  unsubs.push(tcpBus.on('AiAgentResult', handleResult, false))
  unsubs.push(tcpBus.on('AiTaskError', handleTaskError, false))
  unsubs.push(tcpBus.on('AiTaskLevelNotice', handleTaskLevelNotice, false))
  unsubs.push(tcpBus.on('aiSessionStats', handleSessionStats, false))
  unsubs.push(tcpBus.on('GetAiAgentConfigResult', handleConfigResult, false))
  // 外部工具（2026-09-19）：启动告警数据源 + 授权签名回执
  unsubs.push(tcpBus.on('GetAiExternalToolListResult', handleExtToolListResult, false))
  unsubs.push(tcpBus.on('AutoSignAiExternalToolResult', handleExtToolSignResult, false))
  unsubs.push(tcpBus.on('GetAiTaskListResult', handleTaskListResult, false))
  unsubs.push(tcpBus.on('GetAiTaskDetailResult', handleTaskDetailResult, false))
  unsubs.push(tcpBus.on('GetAiHistoryResult', handleHistoryResult, false))
  unsubs.push(tcpBus.on('GuiSideQuestion', handleSideQuestion, false))
  unsubs.push(tcpBus.on('AiBatchAnalyzeVulnResult', handleBatchResult, false))
  unsubs.push(tcpBus.on('GetSetConfig', handleSetConfig, true))
  // TCP 重连后重登记当前会话观看关系（2026-09-12）
  unsubs.push(tcpBus.onStatusChange(onTcpStatusForStream))
  // 会话/分组右键删除、重命名回包（2026-09-10）
  unsubs.push(tcpBus.on('DeleteAiTaskResult', handleDeleteAiTaskResult, false))
  unsubs.push(tcpBus.on('RenameAiTaskResult', handleRenameAiTaskResult, false))
  unsubs.push(tcpBus.on('DeleteAiTaskGroupResult', handleDeleteAiTaskGroupResult, false))
  unsubs.push(tcpBus.on('DeleteAiTasksResult', handleDeleteAiTasksResult, false))
  // 全局点击关闭会话右键菜单（右键本身不触发 click，菜单不会被立即关掉）
  document.addEventListener('click', closeSessionMenu)
  // 初始加载
  loadTaskList()
  // 2026-09-23：**任务聚焦副本不再调 loadConfig / refreshAgentTools / checkExtToolUnsigned**
  //   - loadConfig 会再发 GetAiAgentConfig + GetGuiConfig（副本与主面板各发一份，纯浪费 TCP）；
  //   - checkExtToolUnsigned 的回调会弹「外部工具未签名」告警窗 —— 主面板启动时已查过一次，
  //     每开一个副本再弹一次属于重复打扰（真机上是"每点一次任务列表右键就弹一次窗"）。
  // 副本要用的配置/节点/工具数据都能从 aiConfigBus 的模块级缓存读到（主面板已 cache）。
  if (!isTaskFocusCopy.value) {
    loadConfig()  // 同时拉 AI 配置 + 在线节点（GetGuiConfig 触发 GetSetConfig 回包）
    refreshAgentTools()
    // 外部工具未签名扫描（2026-09-19）：GUI 启动完成即检查"有没有绕过 GUI 拷进目录的工具"，
    // 有则在结果回包里弹告警窗询问是否授权自动签名（见 handleExtToolListResult）。
    // 放在 loadConfig 之后：控制器可能还没连上，失败也无妨——用户切到内置工具 tab 时面板还会再拉一次。
    checkExtToolUnsigned()
    // 监听外部 "ai-analyze" 事件（ScanResult.vue 右键触发）
    window.addEventListener('ai-analyze', onExternalAnalyze as EventListener)
    // 监听批量 AI 分析事件（ScanResult.vue 漏洞右键触发）
    window.addEventListener('ai-batch-analyze', onExternalBatchAnalyze as EventListener)
    // 2026-09-02 修复：左侧树形菜单点 AI 渗透代理时，重新拉一次在线节点。
    // GUI 重启 / 长时间停留其他面板后，切到 AI 面板常看到"无可用 AiAgent"，
    // 因为控制器握手时推的 GetSetConfig 已被 tcpBus 历史缓存淘汰（MAX_HISTORY=50）。
    window.addEventListener('ai-tab-selected', refreshOnlineAgents as EventListener)
  } else {
    // 副本只读缓存（主面板已 cache 过；若副本先挂载则缓存为空，顶栏下拉会短暂为空态，
    // 用户切到内置工具 tab 时 ExternalToolPanel / 设置 tab 会各自再拉一次）
    refreshAgentTools()
  }
  // 报告导出菜单：点击空白处关闭（2026-09-13）
  document.addEventListener('click', onDocClickCloseReportMenu)
})

onUnmounted(() => {
  // 关闭当前会话的流式推送（不再占用 AiAgent→控制器→GUI 的 TCP 带宽）
  if (currentSessionId.value) sendStreamCtrl(currentSessionId.value, false)
  unsubs.forEach(fn => fn())
  window.removeEventListener('ai-analyze', onExternalAnalyze as EventListener)
  window.removeEventListener('ai-batch-analyze', onExternalBatchAnalyze as EventListener)
  window.removeEventListener('ai-tab-selected', refreshOnlineAgents as EventListener)
  document.removeEventListener('click', onDocClickCloseReportMenu)
  document.removeEventListener('click', closeSessionMenu)
  // 收起 Teleport 弹层（节点 hover 详情/右键菜单/重命名弹窗），防卸载后残留
  nodeTip.value.visible = false
  sessionMenu.value.visible = false
  renameDialog.value.visible = false
  // 隐藏思考提示的秒表（2026-09-17）：不清理会在组件卸载后继续每秒触发
  if (hintTimer) { clearInterval(hintTimer); hintTimer = null }
})
</script>

<style scoped>
.ai-agent-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  background: #f1f5f9;
  color: #1e293b;
  font-size: 13px;
}

/* 顶栏 */
.ai-topbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px 16px;
  border-bottom: 1px solid #e2e8f0;
  background: #ffffff;
}
.ai-topbar-left {
  display: flex; align-items: center; gap: 10px;
}
.ai-topbar-right { display: flex; align-items: center; gap: 8px; }
.ai-title { font-weight: 600; font-size: 15px; }
.ai-status-dot {
  width: 8px; height: 8px; border-radius: 50%; background: #666;
}
.ai-status-dot.online { background: #16a34a; box-shadow: 0 0 6px #16a34a; }
.ai-status-text { color: #64748b; font-size: 12px; }

/* ===== P4-T6 节点状态条（2026-09-10 折叠改造：▸/▾ 三角形头行 + 卡片行，同任务历史分组交互） ===== */
.ai-node-bar {
  background: #f8fafc; border-bottom: 1px solid #e2e8f0;
  position: relative; z-index: 40;
}
.ai-node-bar-head {
  display: flex; align-items: center; gap: 6px;
  padding: 5px 14px; cursor: pointer; user-select: none;
}
.ai-node-bar-head:hover { background: #f1f5f9; }
.ai-node-bar-chevron {
  font-size: 10px; color: #94a3b8; width: 12px; flex-shrink: 0;
  transition: transform 0.15s;
}
.ai-node-bar-chevron.open { transform: rotate(90deg); }
.ai-node-bar-title { font-size: 12px; font-weight: 600; color: #64748b; }
.ai-node-bar-summary { font-size: 11px; color: #94a3b8; }
.ai-node-bar-cards {
  display: flex; gap: 8px; padding: 6px 14px;
  overflow-x: auto;
}
.ai-node-card {
  position: relative;
  flex: 0 0 210px; background: #fff; border: 1px solid #e2e8f0;
  border-radius: 6px; padding: 6px 10px; display: flex; flex-direction: column;
  gap: 4px;
}
.ai-node-card.offline { opacity: 0.55; border-color: #cbd5e1; }
.ai-node-card.full { border-color: #f97316; background: #fff7ed; }
.ai-node-card.selected { border-color: #4a80f0; box-shadow: 0 0 0 1px #4a80f0; }
.ai-node-card { cursor: pointer; }
.ai-node-card-head { display: flex; align-items: center; justify-content: space-between; gap: 6px; }
/* 2026-09-11 修复「在线」竖直换行根因：名称作为 flex 子项必须 min-width:0 才能收缩，
   否则其 min-width:auto（内容宽度）会把状态徽标挤出容器、压缩到极窄逐字换行 */
.ai-node-name { flex: 1; min-width: 0; font-size: 12px; font-weight: 600; color: #1e293b;
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.ai-node-status {
  /* 2026-09-11 修复「在线」竖直换行：nowrap + flex-shrink:0 + 最小宽度，徽标绝不被压缩 */
  flex-shrink: 0; white-space: nowrap !important; word-break: keep-all; min-width: 34px; text-align: center;
  font-size: 10px; padding: 1px 6px; border-radius: 8px;
  background: #dcfce7; color: #15803d;
}
.ai-node-status.node-offline { background: #fee2e2; color: #b91c1c; }
.ai-node-card-meta { display: flex; flex-direction: column; gap: 3px; }
.ai-node-metric { display: flex; align-items: center; gap: 6px; }
.ai-metric-label { font-size: 10px; color: #64748b; min-width: 28px; }
.ai-metric-bar {
  flex: 1; height: 5px; background: #e2e8f0; border-radius: 3px; overflow: hidden;
}
.ai-metric-fill { height: 100%; background: #4a80f0; transition: width 0.3s; }
.ai-metric-fill.metric-warn { background: #f97316; }
.ai-metric-fill.metric-crit { background: #dc2626; }
.ai-metric-val { font-size: 11px; color: #1e293b; min-width: 38px; text-align: right; font-variant-numeric: tabular-nums; }
.ai-metric-val.metric-warn { color: #ea580c; font-weight: 600; }

/* hover 详情浮层（2026-09-10 修复遮挡）：Teleport 到 body 的 fixed 弹层。
   旧方案卡内 absolute 浮层被 .ai-node-bar 的 overflow-x:auto 滚动容器裁剪
   （一轴非 visible 时另一轴强制变 auto），z-index 无法逃逸，故改为全局弹层 */
.ai-node-tip-float {
  position: fixed;
  z-index: 9999;
  pointer-events: none; /* 纯展示，不拦截点击 */
  min-width: 200px;
  padding: 8px 10px;
  background: #1e293b; color: #e2e8f0; border-radius: 6px;
  box-shadow: 0 6px 16px rgba(15, 23, 42, 0.25);
  font-size: 11px; white-space: nowrap;
}
.ai-tip-head {
  font-size: 12px; font-weight: 600; color: #f8fafc;
  padding-bottom: 4px; margin-bottom: 4px;
  border-bottom: 1px solid #475569;
}
.ai-tip-row { display: flex; align-items: center; justify-content: space-between; gap: 14px; line-height: 1.9; }
.ai-tip-label { color: #94a3b8; }
.ai-tip-val { font-variant-numeric: tabular-nums; }
.ai-tip-val.metric-warn { color: #fbbf24; font-weight: 600; }
.ai-tip-hint { margin-top: 4px; padding-top: 4px; border-top: 1px dashed #475569;
  color: #94a3b8; font-size: 10px; }

/* ===== 历史任务会话右键菜单（2026-09-10，Teleport 到 body） ===== */
.ai-session-menu {
  position: fixed;
  z-index: 10000;
  min-width: 140px;
  padding: 4px;
  background: #ffffff;
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  box-shadow: 0 8px 24px rgba(15, 23, 42, 0.16);
}
.ai-session-menu-item {
  display: flex; align-items: center; gap: 8px;
  padding: 7px 12px;
  font-size: 12px;
  color: #1e293b;
  border-radius: 4px;
  cursor: pointer;
  user-select: none;
  white-space: nowrap;
}
.ai-session-menu-item svg { flex-shrink: 0; }
.ai-session-menu-item:hover { background: #eff6ff; color: #1d4ed8; }
.ai-session-menu-item.ai-session-menu-danger { color: #dc2626; }
.ai-session-menu-item.ai-session-menu-danger:hover { background: #fef2f2; color: #b91c1c; }
/* 菜单分组分隔线（新建会话 / 详情 等与删除项之间） */
.ai-session-menu-sep { height: 1px; margin: 4px 6px; background: #eef2f7; }

/* ===== 新建会话弹窗（2026-09-12）：三模式选择卡 + 名称 + 内容 ===== */
.ai-newsession-box {
  width: 560px; max-width: calc(100vw - 40px);
  background: #ffffff; border-radius: 10px;
  box-shadow: 0 16px 40px rgba(15, 23, 42, 0.25);
  padding: 18px;
}
.ai-newsession-modes { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; margin-bottom: 14px; }
.ai-newsession-mode {
  display: flex; flex-direction: column; align-items: flex-start; gap: 4px;
  padding: 12px; border: 1px solid #e2e8f0; border-radius: 8px;
  background: #f8fafc; cursor: pointer; text-align: left;
  transition: border-color 0.15s, background 0.15s;
}
.ai-newsession-mode:hover { border-color: #cbd5e1; background: #f1f5f9; }
.ai-newsession-mode.active { border-color: #4a80f0; background: #eff6ff; }
.ai-newsession-mode svg { width: 18px; height: 18px; color: #4a80f0; }
.ai-newsession-mode .m-name { font-size: 13px; font-weight: 600; color: #1e293b; }
.ai-newsession-mode .m-desc { font-size: 11px; color: #64748b; line-height: 1.4; }
.ai-newsession-field { margin-bottom: 12px; }
.ai-newsession-field label { display: block; font-size: 12px; color: #475569; margin-bottom: 5px; font-weight: 500; }
.ai-newsession-textarea {
  width: 100%; box-sizing: border-box; resize: vertical;
  background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 6px;
  padding: 8px 10px; font-size: 12.5px; color: #1e293b; font-family: inherit; line-height: 1.55;
}
.ai-newsession-textarea:focus { outline: 1px solid #4a80f0; border-color: #4a80f0; }
.ai-newsession-tip { font-size: 11px; color: #64748b; line-height: 1.55; margin-bottom: 12px; }

/* ===== 会话重命名弹窗（2026-09-10） ===== */
.ai-rename-mask {
  position: fixed;
  inset: 0;
  z-index: 10001;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(15, 23, 42, 0.35);
}
.ai-rename-box {
  width: 380px;
  max-width: calc(100vw - 40px);
  background: #ffffff;
  border-radius: 8px;
  box-shadow: 0 16px 40px rgba(15, 23, 42, 0.25);
  padding: 16px;
}
.ai-rename-title { font-size: 14px; font-weight: 600; color: #1e293b; margin-bottom: 12px; }

/* ===== 会话详情弹窗（2026-09-11）：复用 rename-mask 弹层视觉，两列信息行 ===== */
.ai-detail-box {
  width: 460px;
  max-width: calc(100vw - 40px);
  max-height: 80vh;
  overflow-y: auto;
  background: #ffffff;
  border-radius: 8px;
  box-shadow: 0 16px 40px rgba(15, 23, 42, 0.25);
  padding: 16px;
}
.ai-detail-rows { display: flex; flex-direction: column; gap: 2px; margin-bottom: 14px; }
.ai-detail-row {
  display: flex; gap: 10px; padding: 5px 0; font-size: 12px;
  border-bottom: 1px dashed #f1f5f9;
}
.ai-detail-row:last-child { border-bottom: none; }
.ai-detail-row-wide { flex-direction: column; gap: 4px; }
.ai-detail-row .lbl {
  flex-shrink: 0; width: 72px; color: #94a3b8; text-align: right;
}
.ai-detail-row .val { color: #1e293b; word-break: break-all; }
.ai-detail-row .val.mono { font-family: Consolas, Monaco, monospace; font-size: 11px; color: #475569; }
.ai-detail-err { color: #dc2626; }
.ai-rename-input {
  width: 100%;
  box-sizing: border-box;
  padding: 7px 10px;
  font-size: 13px;
  color: #1e293b;
  border: 1px solid #cbd5e1;
  border-radius: 5px;
  outline: none;
}
.ai-rename-input:focus { border-color: #4a80f0; box-shadow: 0 0 0 2px rgba(74, 128, 240, 0.15); }
.ai-rename-tip { margin-top: 8px; font-size: 11px; color: #94a3b8; }

.ai-select {
  background: #f1f5f9; color: #1e293b; border: 1px solid #e2e8f0;
  padding: 4px 8px; border-radius: 4px; min-width: 200px;
}

/* ===== 子导航 tab（2026-09-01 四 tab 重构，样式同全局Hook配置 hook-sub-nav-tab）===== */
.ai-sub-nav {
  display: flex; flex-wrap: nowrap; flex-shrink: 0; gap: 8px; padding: 8px 14px;
  overflow: hidden;
  background: #ffffff; border-bottom: 1px solid #e2e8f0;
}
.ai-sub-nav-tab {
  flex: 0 1 auto;
  min-width: 0;
  white-space: nowrap;
  padding: 6px 12px;
  font-size: 12px;
  border: 1px solid #dee2e6;
  border-radius: 4px;
  background: white;
  cursor: pointer;
  display: flex;
  align-items: center;
  gap: 4px;
  color: #495057;
  transition: all 0.2s;
}
.ai-sub-nav-tab:hover { background: #e9ecef; }
.ai-sub-nav-tab.ai-tab-active {
  background: #007bff;
  color: white;
  border-color: #007bff;
}
.ai-tab-icon { flex-shrink: 0; }
/* 宽度不足时 tab 文字单行省略（不换行、不竖排），完整名称见 title */
.ai-tab-label { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

/* 四个 tab 根容器铺满剩余高度（面板是 flex column，tab 组件自身 height:100% 依赖父级分配） */
.ai-agent-panel > .ai-settings-inline,
.ai-agent-panel > .pg-tab,
.ai-agent-panel > .sk-tab {
  flex: 1;
  min-height: 0;
}
.ai-btn {
  background: #e2e8f0; color: #1e293b; border: 1px solid #cbd5e1;
  padding: 5px 10px; border-radius: 4px; cursor: pointer; display: inline-flex;
  align-items: center; gap: 5px; font-size: 12px;
}
.ai-btn:hover { background: #cbd5e1; }
.ai-btn-primary { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.ai-btn-primary:hover { background: #3a6fd8; }
.ai-btn-secondary { background: #e2e8f0; }
.ai-btn-danger { background: #dc2626; border-color: #dc2626; color: #fff; }
.ai-btn-mini { background: transparent; color: #64748b; border: none; cursor: pointer; padding: 2px 6px; }

/* 主体（2026-09-11：任务历史宽度可拖拽——列宽由内联 style 注入，这里只留兜底默认值） */
.ai-body {
  flex: 1; display: grid;
  grid-template-columns: 300px 5px 1fr;
  grid-template-rows: 1fr auto;
  overflow: hidden;
}

/* 列宽拖拽条（2026-09-11）：任务历史 ↔ 会话过程；hover/拖动中高亮 */
.ai-resizer {
  grid-row: 1 / 3; cursor: col-resize; display: flex; align-items: center; justify-content: center;
  background: transparent; transition: background 0.15s;
}
.ai-resizer:hover, .ai-resizer:active { background: #4a80f026; }
.ai-resizer-grip {
  width: 2px; height: 36px; border-radius: 2px; background: #cbd5e1; transition: background 0.15s;
}
.ai-resizer:hover .ai-resizer-grip, .ai-resizer:active .ai-resizer-grip { background: #4a80f0; }

/* 右侧 AI 内容区：单列（事件流/报告 二选一铺满宽） */
.ai-main-top {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.ai-content {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
}

/* 任务级 AI 可观测性提示条（2026-09-12） */
.ai-tasklevel-notice {
  display: flex; align-items: flex-start; gap: 8px;
  margin: 8px 12px 0; padding: 8px 10px;
  border-radius: 8px; font-size: 12.5px; line-height: 1.55;
}
.ai-tasklevel-notice.is-warn { background: #fff7e6; border: 1px solid #ffd591; color: #ad6800; }
.ai-tasklevel-notice.is-info { background: #f0f7ff; border: 1px solid #bae0ff; color: #0958d9; }
.ai-tln-icon { flex: 0 0 auto; font-size: 13px; line-height: 1.4; }
.ai-tln-text { flex: 1 1 auto; word-break: break-word; }
.ai-tln-close {
  flex: 0 0 auto; border: none; background: transparent; cursor: pointer;
  font-size: 15px; line-height: 1; color: inherit; opacity: .6; padding: 0 2px;
}
.ai-tln-close:hover { opacity: 1; }

/* 内容区 tab（会话过程 / 任务报告） */
.ai-content-tabs { display: flex; gap: 4px; }.ai-content-tab {
  padding: 5px 14px; font-size: 12px; border: none; background: transparent;
  color: #64748b; cursor: pointer; border-radius: 6px; position: relative;
  display: inline-flex; align-items: center; gap: 5px;
}
.ai-content-tab:hover { background: #f1f5f9; color: #1e293b; }
.ai-content-tab.active { background: #4a80f01a; color: #4a80f0; font-weight: 600; }
.ai-tab-badge {
  width: 6px; height: 6px; border-radius: 50%; background: #4a80f0; display: inline-block;
}
.ai-stream-sub { font-size: 11px; color: #94a3b8; margin-right: 8px; }
/* 支线提问栏（2026-12-20） */
.ai-sideq-toggle.on { background: #e0f2fe; border-color: #7dd3fc; color: #0369a1; }
.ai-sideq { border-bottom: 1px solid #e2e8f0; background: #f8fafc; padding: 8px 14px; max-height: 260px; overflow: auto; }
.ai-sideq-item { margin-bottom: 6px; font-size: 12px; }
.ai-sideq-q { color: #0369a1; font-weight: 600; }
.ai-sideq-q::before { content: '问：'; }
.ai-sideq-a { white-space: pre-wrap; word-break: break-word; color: #1e293b; margin-top: 2px; }
.ai-sideq-a:empty { display: none; }
.ai-sideq-item.is-error .ai-sideq-a { color: #dc2626; }
.ai-sideq-pending { font-size: 12px; color: #94a3b8; }
.ai-sideq-input { display: flex; gap: 8px; }
.ai-sideq-text { flex: 1; font-size: 12px; padding: 5px 8px; border: 1px solid #cbd5e1; border-radius: 4px; }
.ai-sideq-note { font-size: 11px; color: #94a3b8; margin-top: 4px; }

/* 会话聊天框容器：位于右侧 AI 内容区下方（grid 第 2 列第 2 行，宽度与事件流+报告一致） */
.ai-chat-zone {
  min-width: 0;
  overflow: hidden;
}

/* 任务列表（2026-09-10 折叠帘） */
.ai-task-list {
  grid-row: 1 / 3;
  border-right: 1px solid #e2e8f0; display: flex; flex-direction: column; overflow: hidden;
}
.ai-task-list-header {
  display: flex; justify-content: space-between; align-items: center;
  padding: 10px 14px; border-bottom: 1px solid #e2e8f0; font-weight: 600;
}
.ai-task-list-scroll { flex: 1; overflow-y: auto; }
/* 历史任务标题栏工具组 + 多选操作条（2026-12-20） */
.ai-task-list-tools { display: flex; align-items: center; gap: 4px; }
.ai-btn-mini.ai-multi-toggle { font-size: 14px; line-height: 1; border-radius: 6px; padding: 2px 7px; }
.ai-btn-mini.ai-multi-toggle.on { background: #4a80f01f; color: #4a80f0; }
.ai-multi-bar {
  display: flex; align-items: center; gap: 8px;
  padding: 6px 14px; background: #4a80f00d; border-bottom: 1px solid #e2e8f0; font-size: 12px;
}
.ai-multi-all { display: flex; align-items: center; gap: 4px; cursor: pointer; user-select: none; color: #334155; }
.ai-multi-count { color: #64748b; margin-left: auto; }
.ai-btn.ai-multi-del { padding: 2px 10px; font-size: 12px; }
.ai-task-check { margin-left: 4px; cursor: pointer; accent-color: #4a80f0; flex-shrink: 0; }

/* 第二层：漏洞分组头（2026-09-11 三层折叠） */
.ai-vuln-group { border-top: 1px dashed #eef2f7; }
.ai-vuln-group:first-child { border-top: none; }
.ai-vuln-group-head {
  display: flex; align-items: center; gap: 6px;
  padding: 6px 12px 6px 22px; cursor: pointer; user-select: none;
}
.ai-vuln-group-head:hover { background: #f8fafc; }
.ai-vuln-group-head.open { background: #4a80f00a; }
.ai-vuln-group-body { background: #f8fafc; }

/* 2026-09-11 三层树每层左侧彩色 SVG 图标（chevron 右侧）：
   任务层=文件夹(蓝) / 漏洞层=盾牌×(红) / 会话层=聊天气泡(紫)；
   尺寸放大到 24px（用户指定），flex-shrink 防挤压，颜色跟随层级语义 */
.ai-tree-icon {
  width: 24px; height: 24px; flex-shrink: 0;
  stroke-width: 2;
}
.icon-task { color: #4a80f0; }        /* 任务层：文件夹 蓝 */
.icon-vuln { color: #dc2626; }        /* 漏洞层：盾牌警示 红 */
.icon-session { color: #7c3aed; }     /* 会话层：聊天气泡 紫（自由会话/其它） */
/* 2026-09-13 会话图标按用途区分配色 */
.icon-pentest { color: #ea580c; }     /* AI 渗透分析（任务级渗透）：准星 橙 */
.icon-verify { color: #16a34a; }      /* 漏洞验证：盾牌勾选 绿 */
.icon-audit { color: #0891b2; }       /* 代码审计构建 POC：代码括号 青 */
/* 2026-09-13 漏洞层图标按类型配色（名称关键字自动识别，见 utils/vulnIcon.ts） */
.icon-vuln-sql { color: #2563eb; }     /* SQL 注入：数据库 蓝 */
.icon-vuln-xss { color: #ea580c; }     /* XSS：小虫 橙 */
.icon-vuln-rce { color: #dc2626; }     /* 命令/代码执行：终端 红 */
.icon-vuln-auth { color: #7c3aed; }    /* 未授权/认证/弱口令：挂锁 紫 */
.icon-vuln-ssrf { color: #0891b2; }    /* SSRF：地球 青 */
.icon-vuln-upload { color: #16a34a; }  /* 上传/文件读取：上箭头 绿 */
.icon-vuln-info { color: #b45309; }    /* 信息泄露/目录/敏感信息：放大镜 琥珀 */
.icon-vuln-cve { color: #be185d; }     /* CVE：吊牌 玫红 */
.icon-vuln-generic { color: #dc2626; } /* 未识别：盾牌 红（原统一图标） */

/* 任务分组（折叠帘头） */
.ai-task-group { border-bottom: 1px solid #eef2f7; }
.ai-task-group-head {
  display: flex; align-items: center; gap: 8px;
  padding: 9px 12px; cursor: pointer; user-select: none;
  border-left: 3px solid transparent;
  transition: background 0.15s, border-color 0.15s;
}
.ai-task-group-head:hover { background: #f8fafc; border-left-color: #cbd5e1; }
.ai-task-group-head.open { background: #4a80f00d; border-left-color: #4a80f0; }
.ai-group-chevron {
  font-size: 10px; color: #94a3b8; width: 12px; flex-shrink: 0;
  transition: transform 0.15s;
}
.ai-task-group-head.open .ai-group-chevron { transform: rotate(90deg); }
.ai-group-head-main { flex: 1; min-width: 0; }
.ai-group-head-row { display: flex; align-items: center; gap: 6px; }
.ai-group-count {
  flex-shrink: 0; font-size: 10px; color: #64748b; background: #f1f5f9;
  border-radius: 8px; padding: 0 7px; line-height: 16px; white-space: nowrap;
}
.ai-group-taskid { font-size: 10px; color: #b0bcc9; margin-top: 2px;
  font-family: 'JetBrains Mono', monospace; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ai-task-group-body { border-top: 1px dashed #eef2f7; background: #fbfcfe; }

/* 会话来源标签（小字体胶囊，2026-09-10） */
.ai-task-tag {
  flex-shrink: 0; font-size: 9px; padding: 0 6px; line-height: 15px;
  border-radius: 8px; white-space: nowrap; font-weight: 500;
}
.trg-verify { background: #e0ecff; color: #2563eb; }
.trg-auto { background: #ede9fe; color: #7c3aed; }
.trg-audit { background: #fef3c7; color: #b45309; }

/* 2026-09-11 会话行改「图标左列 + 内容右列」两栏：24px 图标跨两行垂直居中，
   状态行与来源标签行都在图标右侧（不再出现标签被压到图标下方的空档） */
.ai-task-item {
  display: flex; align-items: stretch; gap: 8px;
  padding: 8px 12px 8px 24px; border-bottom: 1px solid #f1f5f9; cursor: pointer;
}
.ai-task-item:last-child { border-bottom: none; }
.ai-task-item:hover { background: #ffffff; }
.ai-task-item.active { background: #4a80f02a; border-left: 3px solid #4a80f0; padding-left: 21px; }
.ai-task-item-left { display: flex; align-items: center; flex-shrink: 0; }
.ai-task-item-main { flex: 1; min-width: 0; }
.ai-task-item-row { display: flex; align-items: center; gap: 6px; min-width: 0; }
/* 2026-09-11 第二行（标签+token）：位于状态行下方，左对齐不与状态挤行 */
.ai-task-item-sub { margin-top: 2px; gap: 6px; }
/* 会话自定义名（2026-09-10 右键重命名）：加粗深色，与状态徽标并排 */
.ai-task-name {
  font-size: 12px; font-weight: 600; color: #1e293b;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 120px;
}
.ai-task-vuln { flex: 1; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ai-task-item-meta { display: flex; justify-content: space-between; font-size: 11px; color: #64748b; margin-top: 4px; }
/* 相对时间（2026-09-11：刚刚/N分钟/N小时/N天；悬浮 title 显示完整时间） */
.ai-task-time { color: #94a3b8; font-size: 11px; margin-left: auto; flex-shrink: 0; white-space: nowrap; }
.ai-task-token { font-size: 11px; color: #94a3b8; }
.ai-task-item-sub .ai-task-token { margin-left: auto; }
.ai-task-conclusion { font-size: 11px; color: #475569; margin-top: 4px; line-height: 1.4; }
.ai-task-status {
  font-size: 10px; padding: 1px 6px; border-radius: 3px; text-transform: uppercase;
  flex-shrink: 0;
}
.status-queued { background: #b45309; color: #fff; }
.status-running { background: #4a80f0; color: #fff; }
.status-done { background: #15803d; color: #fff; }
.status-failed { background: #dc2626; color: #fff; }
.status-stopped { background: #757575; color: #fff; }
.status-refused { background: #ea580c; color: #fff; }

/* 事件流 */
/* position: relative 供「回到底部」悬浮按钮定位（2026-09-16） */
.ai-stream { display: flex; flex-direction: column; overflow: hidden; position: relative; }
/* 回到底部：仅在用户手动上翻（暂停自动跟随）时出现，绝对定位不挤压事件流布局 */
.ai-stream-jump {
  position: absolute; right: 20px; bottom: 14px; z-index: 3;
  display: inline-flex; align-items: center; gap: 4px;
  padding: 5px 10px; border-radius: 999px;
  border: 1px solid #cbd5e1; background: rgba(255, 255, 255, 0.96);
  color: #334155; font-size: 11px; cursor: pointer;
  box-shadow: 0 2px 8px rgba(15, 23, 42, 0.14);
}
.ai-stream-jump:hover { border-color: #4a80f0; color: #4a80f0; }
.ai-stream-header {
  display: flex; justify-content: space-between; align-items: center;
  padding: 10px 16px; border-bottom: 1px solid #e2e8f0; font-weight: 600;
}
.ai-stream-body { flex: 1; overflow-y: auto; padding: 12px 16px; }
/* 会话过程 = 聊天框式左右分栏（2026-09-17 用户要求）
   - 左（evrow-ai）：AI 的思考/操作/观察 —— 与"助手回复"同侧
   - 右（evrow-system / evrow-human）：系统自动发送、人工干预 —— 与"用户发言"同侧
   事件卡自带左侧色条（按类型），这里只负责对齐、限宽与来源徽标。 */
.ai-event-row { display: flex; margin-bottom: 8px; }
.evrow-ai { justify-content: flex-start; }
.evrow-system, .evrow-human { justify-content: flex-end; }
/* 卡片限宽：留出对侧空白，一眼看出对话方向（窄窗时自动收窄） */
.ai-event-row > .ai-event { max-width: min(880px, 84%); }
/* 来源徽标（AI / 系统 / 人工干预）：与类型标签并排，颜色区分来源 */
.ai-event-origin {
  display: inline-flex; align-items: center;
  padding: 1px 7px; border-radius: 999px;
  font-size: 10px; font-weight: 700; letter-spacing: .2px;
  border: 1px solid transparent;
}
.origin-ai { background: #eef2ff; color: #4338ca; border-color: #dfe3ff; }
/* 右侧（系统/人工）事件的色条镜像到右边：聊天框里"靠右的卡片"左边条会显得别扭 */
.evrow-system > .ai-event,
.evrow-human > .ai-event { border-left-width: 1px; border-left-color: #eef2f7; border-right: 3px solid #cbd5e1; }
.evrow-system > .ev-thought,        .evrow-human > .ev-thought        { border-right-color: #7c3aed; }
.evrow-system > .ev-action,         .evrow-human > .ev-action         { border-right-color: #f97316; }
.evrow-system > .ev-observation,    .evrow-human > .ev-observation    { border-right-color: #16a34a; }
.evrow-system > .ev-screenshot,     .evrow-human > .ev-screenshot     { border-right-color: #4a80f0; }
.evrow-system > .ev-confirm_request,.evrow-human > .ev-confirm_request{ border-right-color: #dc2626; }
.evrow-system > .ev-warn,           .evrow-human > .ev-warn           { border-right-color: #ea580c; }
.evrow-system > .ev-error,          .evrow-human > .ev-error          { border-right-color: #dc2626; }
.evrow-system > .ev-info,           .evrow-human > .ev-info           { border-right-color: #94a3b8; }
.evrow-system > .ev-user_hint,      .evrow-human > .ev-user_hint      { border-right-color: #2563eb; }


.origin-system { background: #f1f5f9; color: #475569; border-color: #e2e8f0; }
.origin-human { background: #ecfdf5; color: #047857; border-color: #d1fae5; }

.ai-event {
  padding: 8px 10px; border-radius: 8px;
  background: #ffffff; border: 1px solid #eef2f7; border-left: 3px solid #cbd5e1;
  font-size: 12px; line-height: 1.5;
}
/* 事件卡片左侧色条按类型着色（与头部标签呼应） */
.ev-thought         { border-left-color: #7c3aed; }
.ev-action          { border-left-color: #f97316; }
.ev-observation     { border-left-color: #16a34a; }
.ev-screenshot      { border-left-color: #4a80f0; }
.ev-confirm_request { border-left-color: #dc2626; background: #fff5f5; }
.ev-warn            { border-left-color: #ea580c; background: #fffaf2; }
.ev-error           { border-left-color: #dc2626; background: #fff5f5; }
.ev-info            { border-left-color: #94a3b8; background: #fafbfc; }
.ev-user_hint       { border-left-color: #2563eb; background: #f5f9ff; }
.ai-event-time { color: #94a3b8; margin-right: 6px; font-family: 'JetBrains Mono', monospace; font-size: 11px; }
/* 事件头部：时间 + 类型标签（带图标）一排 */
.ai-event-head { display: flex; align-items: center; gap: 6px; margin-bottom: 2px; }
.ai-event-tag {
  display: inline-flex; align-items: center; gap: 4px;
  padding: 1px 8px; border-radius: 999px; font-size: 10px; font-weight: 600;
  background: #e2e8f0; color: #475569;
}
.ai-event-tag-ico { width: 11px; height: 11px; flex-shrink: 0; }
/* 类型标签配色（轻底深字，与气泡呼应） */
.tag-thought         { background: #ede9fe; color: #7c3aed; }
.tag-action          { background: #ffedd5; color: #c2410c; }
.tag-observation     { background: #dcfce7; color: #15803d; }
.tag-screenshot      { background: #e0ecff; color: #2563eb; }
.tag-confirm_request { background: #fee2e2; color: #b91c1c; }
.tag-warn            { background: #fef3c7; color: #b45309; }
.tag-error           { background: #fee2e2; color: #dc2626; }
.tag-info            { background: #e2e8f0; color: #475569; }
.tag-user_hint       { background: #dbeafe; color: #1d4ed8; }
.tag-injection       { background: #ffe4e6; color: #be123c; font-weight: 600; }
.ai-event-tool { color: #f97316; font-family: monospace; font-size: 11px; }
.ai-event-content { margin-top: 4px; white-space: pre-wrap; word-break: break-word; color: #334155; }
/* 纯文本事件（info/error/warn/screenshot）内容：轻量气泡底，与其它气泡视觉统一 */
.ai-event-plain {
  padding: 6px 10px; border-radius: 8px;
  background: #f8fafc; border: 1px solid #eef2f7;
  color: #475569; white-space: pre-wrap; word-break: break-word; line-height: 1.55;
}

/* 2026-09-10 思考气泡（对齐 zcode/codex）：完成后会话中仅一行结果摘要，
   点击展开完整思考过程（链条视图） */
.ai-thought-bubble {
  padding: 6px 10px; margin-top: 2px; border-radius: 8px;
  background: #f5f3ff; border: 1px solid #e9e2ff;
  transition: background 0.15s;
}
/* 用户引导提示气泡（2026-09-15）：右对齐 + 蓝色底，与 AI 侧气泡一眼可分。
   max-width 留出左边距，长提示自然换行（pre-wrap 保留用户输入的换行）。 */
.ai-user-bubble {
  margin: 2px 0 2px auto; max-width: 78%;
  padding: 7px 11px; border-radius: 10px;
  background: #e8f1ff; border: 1px solid #cfe1ff;
  color: #1e3a8a; font-size: 12px; line-height: 1.6;
  white-space: pre-wrap; word-break: break-word;
  user-select: text;
}
.ai-thought-bubble:hover { background: #ede9fe; }
.ai-thought-bubble-tag { font-size: 11px; color: #7c3aed; font-weight: 600; margin-right: 8px; }
.ai-thought-bubble-summary { color: #475569; font-size: 12px; }
.ai-thought-chain {
  margin-top: 6px; padding: 8px 10px;
  border-left: 2px solid #c4b5fd; background: #ffffff;
  white-space: pre-wrap; word-break: break-word;
  color: #475569; font-size: 12px; line-height: 1.6; border-radius: 0 4px 4px 0;
  max-height: 320px; overflow-y: auto;
}
/* ===== 2026-09-12 气泡交互改造：只有头部/边框可折叠，内容区可选中复制 =====
   旧实现把 @click 挂在气泡容器上，点击内容（想选中复制）会连带触发折叠。
   现改为：折叠只由头部 .ai-bubble-head / .ai-tool-head / .ai-obs-head 触发，
   内容区 .ai-*-chain / .ai-tool-args 阻止冒泡且可选中；展开态左侧提供「复制」按钮。 */
.ai-bubble-head { display: flex; align-items: center; gap: 6px; min-width: 0; cursor: pointer; }
.ai-bubble-spacer { flex: 1; min-width: 0; }
/* 复制按钮（展开态显示，位于内容左侧/头部右侧） */
.ai-bubble-copy {
  flex-shrink: 0; display: inline-flex; align-items: center; gap: 4px;
  font-size: 10px; color: #4a80f0; background: #eef4ff; border: 1px solid #dbe7ff;
  border-radius: 999px; padding: 1px 8px; cursor: pointer;
  transition: background 0.15s, color 0.15s, border-color 0.15s;
}
.ai-bubble-copy svg { width: 10px; height: 10px; }
.ai-bubble-copy:hover { background: #4a80f0; color: #fff; border-color: #4a80f0; }
.ai-event-chain-actions { display: flex; align-items: center; gap: 8px; margin-top: 4px; }
/* 内容区可选中并复制（不再触发容器折叠） */
.ai-thought-chain, .ai-tool-args, .ai-obs-chain, .ai-event-chain { user-select: text; cursor: text; }

/* ===== 2026-09-11 调用工具气泡（现代胶囊风）：SVG 图标 +「调用工具」+ 工具名胶囊 + 实际内容 ===== */
.ai-tool-bubble {
  margin-top: 2px; padding: 8px 10px; border-radius: 10px;
  border: 1px solid #e2e8f0; background: #f8fafc;
  transition: border-color 0.15s, background 0.15s;
}
.ai-tool-bubble:hover { border-color: #cbd5e1; background: #f1f5f9; }
.ai-tool-bubble.expanded { border-color: #93c5fd; background: #eff6ff; }
.ai-tool-head { display: flex; align-items: center; gap: 6px; min-width: 0; flex-wrap: wrap; }
.ai-tool-ico {
  flex-shrink: 0; width: 18px; height: 18px; border-radius: 5px;
  display: inline-flex; align-items: center; justify-content: center;
}
.ai-tool-ico svg { width: 12px; height: 12px; }
/* 工具图标分类配色（轻底深字，现代胶囊观感） */
.tool-ico-http    { background: #e0ecff; color: #2563eb; } /* 网络请求 蓝 */
.tool-ico-browser { background: #dcfce7; color: #16a34a; } /* 浏览器 绿 */
.tool-ico-code    { background: #ede9fe; color: #7c3aed; } /* 代码/执行 紫 */
.tool-ico-finish  { background: #fef3c7; color: #b45309; } /* 收尾 琥珀 */
.tool-ico-search  { background: #e0f2fe; color: #0369a1; } /* 搜索/提取 青 */
.tool-ico-oob     { background: #fee2e2; color: #dc2626; } /* 反连 OOB 红 */
.tool-ico-default { background: #f1f5f9; color: #64748b; } /* 默认 灰 */
.ai-tool-call { font-size: 12px; color: #64748b; font-weight: 500; }
/* 工具名胶囊（标签风，重点视觉元素） */
.ai-tool-name-capsule {
  display: inline-flex; align-items: center;
  padding: 1px 9px; border-radius: 999px;
  font-size: 11px; font-weight: 600; font-family: 'JetBrains Mono', 'Consolas', monospace;
  background: linear-gradient(135deg, #4a80f0, #6d5ef0);
  color: #ffffff; letter-spacing: 0.2px;
}
/* 观察气泡内的工具胶囊：绿色系区分「结果」语境 */
.ai-tool-name-capsule.obs { background: linear-gradient(135deg, #16a34a, #22c55e); }
/* ── 审计自动构建 POC 的动作（2026-09-16）──
   与普通工具调用**在视觉上区分开**（用户要求）：它虽然同样是外发请求（Tool=http_request），
   但**不是模型选的工具**，而是审计阶段程序化构造的验证动作。
   用琥珀/橙色系 + 虚线边框表达"这是流程自动产生的动作"，与 ReAct 的蓝色实线调用区分。 */
.ai-tool-bubble.from-audit-poc {
  border-style: dashed; border-color: #fcd34d; background: #fffbeb;
}
.ai-tool-bubble.from-audit-poc:hover { border-color: #fbbf24; background: #fef3c7; }
.ai-tool-bubble.from-audit-poc.expanded { border-color: #f59e0b; background: #fef9e7; }
.ai-tool-bubble.from-audit-poc .ai-tool-call { color: #b45309; font-weight: 600; }
.ai-tool-bubble.from-audit-poc .ai-tool-name-capsule {
  background: linear-gradient(135deg, #f59e0b, #f97316);
}
.ai-tool-url {
  font-size: 11px; color: #2563eb; font-family: 'JetBrains Mono', monospace;
  max-width: 320px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.ai-tool-arg-preview {
  flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  color: #94a3b8; font-size: 11px;
}
/* 展开/收起小按钮（气泡头部右侧，点击头部任意处也可切换） */
.ai-tool-toggle {
  flex-shrink: 0; margin-left: auto; font-size: 10px; color: #4a80f0;
  padding: 1px 7px; border-radius: 999px; background: #eef4ff;
}
.ai-tool-args {
  margin-top: 6px; padding: 8px 10px; border-radius: 0 6px 6px 0;
  border-left: 2px solid #93c5fd; background: #ffffff;
  white-space: pre-wrap; word-break: break-word;
  color: #334155; font-size: 11.5px; line-height: 1.55;
  font-family: 'JetBrains Mono', monospace;
  max-height: 320px; overflow-y: auto;
}

/* ===== 2026-09-11 观察气泡：带边框，点击边框收起/展开（几千行响应不再滚到底部收）===== */
.ai-obs-bubble {
  margin-top: 2px; padding: 8px 10px; border-radius: 10px;
  border: 1px solid #e2e8f0; background: #ffffff;
  transition: border-color 0.15s, background 0.15s;
}
.ai-obs-bubble:hover { border-color: #cbd5e1; background: #f8fafc; }
.ai-obs-bubble.expanded { border-color: #f0abfc; background: #fdf4ff; }
.ai-obs-head { display: flex; align-items: center; gap: 6px; min-width: 0; flex-wrap: wrap; }
.ai-obs-ico { flex-shrink: 0; width: 14px; height: 14px; color: #a855f7; }
.ai-obs-tag { font-size: 11px; color: #7e22ce; font-weight: 600; }
.ai-obs-summary {
  flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  color: #64748b; font-size: 11.5px;
}
.ai-obs-meta { flex-shrink: 0; font-size: 10px; color: #b0bcc9; font-variant-numeric: tabular-nums; }
.ai-obs-chain {
  margin-top: 6px; padding: 8px 10px; border-radius: 0 6px 6px 0;
  border-left: 2px solid #f0abfc; background: #ffffff;
  white-space: pre-wrap; word-break: break-word;
  color: #475569; font-size: 11.5px; line-height: 1.55;
  font-family: 'JetBrains Mono', monospace;
  max-height: 340px; overflow-y: auto;
}

/* 2026-09-10 思考中单行打字机：同一行快速打印（横向滚到最右），点击展开链条视图 */
.ai-live-thought {
  display: flex; align-items: center; gap: 8px;
  padding: 7px 10px; margin: 2px 0;
  background: #f5f3ff; border: 1px solid #e9e2ff; border-radius: 6px;
  font-size: 12px; cursor: pointer;
}
.ai-live-thought.expanded { align-items: flex-start; flex-direction: column; }
.ai-live-tag { flex-shrink: 0; font-size: 11px; color: #7c3aed; font-weight: 600; white-space: nowrap; }
/* 「临时」标记（2026-09-16）：明确告诉用户这个气泡是**瞬态**的——
   实时思考过程只在当前步骤内显示，步骤结束即收起（不进会话历史）。
   用户原话："相当于实时思考过程过来之后是在一个临时的气泡里面显示"。 */
.ai-live-temp {
  flex-shrink: 0; font-size: 10px; color: #a78bfa; border: 1px solid #ddd6fe;
  background: #f5f3ff; border-radius: 999px; padding: 0 5px; line-height: 1.6;
}
/* 单行模式：文本不换行、超出隐藏，配合横向滚动实现"同一行快速打印" */
.ai-live-thought:not(.expanded) .ai-live-text {
  flex: 1; min-width: 0;
  white-space: nowrap; overflow: hidden; scroll-behavior: smooth;
  color: #6b21a8; font-family: 'JetBrains Mono', monospace;
}
.ai-live-chain {
  width: 100%; margin-top: 6px; padding: 8px 10px;
  border-left: 2px solid #c4b5fd; background: #ffffff;
  white-space: pre-wrap; word-break: break-word;
  color: #475569; font-size: 12px; line-height: 1.6; border-radius: 0 4px 4px 0;
  max-height: 320px; overflow-y: auto;
}
.ai-live-cursor { color: #7c3aed; animation: ai-blink 1s step-end infinite; flex-shrink: 0; }
.ai-live-cursor.chain { align-self: flex-start; }
@keyframes ai-blink { 50% { opacity: 0; } }
.ai-live-hint { flex-shrink: 0; font-size: 10px; color: #a78bfa; }
.ai-event-url { color: #2563eb; font-size: 11px; margin-top: 2px; font-family: 'JetBrains Mono', monospace; }
.ai-event-shot { max-width: 100%; margin-top: 6px; border: 1px solid #cbd5e1; border-radius: 6px; box-shadow: 0 1px 4px rgba(15,23,42,0.06); }
.ai-event-shot.shot-thumb {
  max-height: 64px;
  cursor: zoom-in;
  object-fit: cover;
  object-position: top;
}
.ai-event-truncated {
  padding: 6px 10px; margin-bottom: 6px; border-radius: 4px;
  background: #fef9c3; color: #854d0e; font-size: 12px; text-align: center;
}
.ai-event-fold {
  padding: 6px 10px; margin-bottom: 6px; border-radius: 4px;
  background: #f1f5f9; color: #64748b; font-size: 12px; text-align: center;
  border: 1px dashed #cbd5e1; cursor: pointer;
}
.ai-event-fold:hover { background: #e2e8f0; }
.ai-event-expand { color: #2563eb; cursor: pointer; margin-left: 4px; }

/* 2026-09-10 通用内容折叠：摘要行 + 可滚动链条盒（动作/观察/提示等全类型）
   2026-09-11 美化：升级为圆角边框气泡，与调用工具/观察气泡视觉统一 */
.ai-ev-collapsed {
  display: flex; align-items: center; gap: 8px;
  padding: 6px 10px; border-radius: 8px; cursor: pointer;
  background: #f8fafc; border: 1px solid #e2e8f0;
  transition: border-color 0.15s, background 0.15s;
}
.ai-ev-collapsed:hover { background: #f1f5f9; border-color: #cbd5e1; }
.ai-ev-summary {
  flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  color: #64748b;
}
.ai-ev-meta { flex-shrink: 0; font-size: 10px; color: #b0bcc9; font-variant-numeric: tabular-nums; }
.ai-event-chain {
  margin-top: 6px; padding: 8px 10px;
  background: #f8fafc; border: 1px solid #e2e8f0; border-left: 3px solid #cbd5e1;
  border-radius: 6px;
  white-space: pre-wrap; word-break: break-word;
  color: #475569; font-size: 11.5px; line-height: 1.55;
  font-family: 'JetBrains Mono', monospace;
  max-height: 340px; overflow-y: auto;
}

.ai-empty { padding: 40px; text-align: center; color: #64748b; }

/* 报告（2026-09-10：铺满窗口宽度的 tab 视图） */
.ai-report {
  flex: 1; display: flex; flex-direction: column; overflow: hidden;
  min-width: 0; min-height: 0;
}
.ai-report-body {
  flex: 1; overflow-y: auto; min-height: 0;
}
.ai-report-summary { padding: 12px 16px; border-bottom: 1px solid #e2e8f0; display: flex; gap: 24px; flex-wrap: wrap; }
.ai-report-row { font-size: 12px; }
.ai-report-label { color: #64748b; display: inline-block; min-width: 60px; }
.ai-report-value.risk-yes { color: #dc2626; font-weight: 600; }
.ai-report-value.risk-no { color: #64748b; }
.ai-evidence { flex: 1 1 320px; }
.ai-evidence pre {
  background: #f1f5f9; padding: 6px; border-radius: 3px; margin-top: 4px;
  font-size: 11px; max-height: 120px; overflow: auto; white-space: pre-wrap;
}
.ai-report-md {
  padding: 14px 20px; line-height: 1.7; font-size: 13px;
}
.ai-report-md :deep(h1) { font-size: 17px; margin: 12px 0 8px; color: #1e293b; }
.ai-report-md :deep(h2) { font-size: 15px; margin: 10px 0 6px; }
.ai-report-md :deep(h3) { font-size: 14px; margin: 8px 0 4px; }
.ai-report-md :deep(p) { margin: 6px 0; }
.ai-report-md :deep(ul) { margin: 6px 0 6px 20px; }
.ai-report-md :deep(code) {
  background: #f1f5f9; padding: 1px 4px; border-radius: 2px;
  font-family: monospace; color: #f97316;
}
.ai-report-md :deep(.ai-md-code) {
  background: #f1f5f9; padding: 8px; border-radius: 3px; font-size: 11px;
  overflow-x: auto; margin: 6px 0;
}

/* ===== HTTP 交互（报告重放联动） ===== */
.ai-exchange-box {
  border-top: 1px solid #e2e8f0; padding: 10px 16px; overflow-y: auto;
  max-height: 40%;
}
.ai-exchange-header { font-weight: 600; font-size: 12px; margin-bottom: 6px; color: #1e293b; }
.ai-exchange-row {
  display: flex; align-items: center; gap: 6px; padding: 4px 0;
  font-size: 11px; border-bottom: 1px dashed #f1f5f9;
}
.ai-exchange-method {
  min-width: 44px; text-align: center; padding: 1px 4px; border-radius: 3px;
  background: #e2e8f0; color: #334155; font-weight: 600; font-size: 10px;
}
.ai-exchange-method.m-post { background: #fde68a; color: #92400e; }
.ai-exchange-method.m-delete { background: #fee2e2; color: #b91c1c; }
.ai-exchange-method.m-put { background: #dbeafe; color: #1d4ed8; }
.ai-exchange-url { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  color: #2563eb; font-family: monospace; }
.ai-exchange-status { min-width: 28px; text-align: right; font-family: monospace; }
.ai-exchange-status.st-ok { color: #16a34a; }
.ai-exchange-status.st-err { color: #dc2626; }

/* 代码审计发现（五期 2026-08-29） */
.ai-audit-box {
  background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 6px;
  padding: 10px 12px; margin-top: 10px;
}
.ai-audit-header { font-weight: 600; font-size: 12px; margin-bottom: 8px; color: #1e293b; }
.ai-audit-row {
  background: #fff; border: 1px solid #e2e8f0; border-radius: 4px;
  padding: 8px 10px; margin-bottom: 6px;
}
.ai-audit-row.st-false_positive { opacity: 0.6; background: #f8fafc; }
.ai-audit-row.st-confirmed { border-left: 3px solid #dc2626; }
.ai-audit-row.st-need_more_info { border-left: 3px solid #f97316; }
.ai-audit-head { display: flex; gap: 6px; align-items: center; font-size: 12px; flex-wrap: wrap; }
.ai-audit-badge { padding: 1px 6px; border-radius: 3px; font-size: 11px; font-weight: 500; }
.ai-audit-badge.lv-4 { background: #fecaca; color: #991b1b; }
.ai-audit-badge.lv-3 { background: #fed7aa; color: #9a3412; }
.ai-audit-badge.lv-2 { background: #fef08a; color: #854d0e; }
.ai-audit-badge.lv-1 { background: #bfdbfe; color: #1e40af; }
.ai-audit-badge.st { background: #e0e7ff; color: #3730a3; }
.ai-audit-rule { font-weight: 600; color: #1e293b; }
.ai-audit-loc { color: #475569; font-family: ui-monospace, 'JetBrains Mono', monospace; font-size: 11px; }
.ai-audit-snippet {
  margin: 6px 0 0; padding: 6px 8px; background: #f1f5f9; border-radius: 3px;
  font-size: 11px; line-height: 1.5; color: #1e293b; overflow-x: auto; white-space: pre-wrap; word-break: break-all;
}
.ai-audit-note { margin-top: 4px; font-size: 11px; color: #64748b; font-style: italic; }

/* 确认弹窗 */
.ai-confirm-mask {
  position: fixed; inset: 0; background: rgba(15,23,42,0.4);
  display: flex; align-items: center; justify-content: center; z-index: 9999;
}
.ai-confirm-box {
  background: #ffffff; border: 1px solid #e2e8f0; border-radius: 6px;
  width: 480px; max-width: 90vw; padding: 20px;
}
.ai-confirm-title { font-size: 15px; font-weight: 600; margin-bottom: 12px; color: #dc2626; }
.ai-plan-list { display: flex; flex-direction: column; gap: 6px; margin: 6px 0 4px; max-height: 46vh; overflow: auto; }
.ai-plan-item {
  display: flex; gap: 10px; padding: 8px 10px; cursor: pointer;
  border: 1px solid #e2e8f0; border-radius: 8px; background: #fff;
  transition: border-color .12s ease, box-shadow .12s ease, background .12s ease;
}
.ai-plan-item:hover { border-color: #a5b4fc; }
.ai-plan-item.selected { border-color: #7c3aed; background: #f5f3ff; box-shadow: 0 0 0 2px rgba(124, 58, 237, .15); }
.ai-plan-radio {
  flex-shrink: 0; width: 14px; height: 14px; margin-top: 2px; border-radius: 50%;
  border: 2px solid #cbd5e1; box-sizing: border-box; background: #fff;
}
.ai-plan-item.selected .ai-plan-radio { border-color: #7c3aed; background: #7c3aed; box-shadow: inset 0 0 0 3px #fff; }
.ai-plan-main { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; }
.ai-plan-head { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.ai-plan-idx { font-size: 11px; color: #94a3b8; font-variant-numeric: tabular-nums; }
.ai-plan-title { font-size: 13px; font-weight: 600; color: #1e293b; }
.ai-plan-rec { font-size: 10px; padding: 1px 6px; border-radius: 9px; background: #ede9fe; color: #7c3aed; }
.ai-plan-detail { font-size: 12px; color: #475569; line-height: 1.5; word-break: break-word; white-space: pre-wrap; }
.ai-plan-risk { font-size: 11px; color: #b45309; line-height: 1.4; word-break: break-word; }
.ai-plan-tip { font-size: 11px; color: #94a3b8; margin-top: 2px; }
.ai-confirm-row { display: flex; gap: 10px; margin-bottom: 6px; font-size: 12px; }
.ai-confirm-row .lbl { color: #64748b; min-width: 60px; }
.ai-confirm-row .val { flex: 1; word-break: break-all; }
.ai-confirm-row pre.val { background: #f1f5f9; padding: 6px; border-radius: 3px; margin: 0; }
.ai-confirm-tip { color: #64748b; font-size: 11px; margin: 12px 0; }
/* 风险分块（2026-12-20）：分数 + 档位 + 命中理由 */
.ai-confirm-risk { margin: 10px 0 2px; padding: 8px 10px; border-radius: 6px; border: 1px solid #e2e8f0; background: #f8fafc; }
.ai-confirm-risk--High { border-color: #fecaca; background: #fef2f2; }
.ai-confirm-risk--Medium { border-color: #fde68a; background: #fffbeb; }
.ai-confirm-risk-head { display: flex; align-items: baseline; gap: 8px; }
.ai-confirm-risk-score { font-size: 22px; font-weight: 700; line-height: 1; color: #0f172a; }
.ai-confirm-risk--High .ai-confirm-risk-score { color: #dc2626; }
.ai-confirm-risk--Medium .ai-confirm-risk-score { color: #d97706; }
.ai-confirm-risk-lbl { font-size: 12px; color: #64748b; }
.ai-confirm-risk-level { font-size: 11px; padding: 1px 8px; border-radius: 9px; background: #e2e8f0; color: #334155; font-weight: 600; }
.ai-confirm-risk--High .ai-confirm-risk-level { background: #dc2626; color: #fff; }
.ai-confirm-risk--Medium .ai-confirm-risk-level { background: #f59e0b; color: #fff; }
.ai-confirm-risk-reasons { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 8px; }
.ai-confirm-risk-chip { font-size: 11px; padding: 2px 8px; border-radius: 10px; background: #fff; border: 1px solid #e2e8f0; color: #334155; }
.ai-confirm-actions { display: flex; justify-content: flex-end; gap: 8px; }

/* 内置工具 tab（2026-09-01 新增） */
.ai-tools-panel { display: flex; flex-direction: column; flex: 1; overflow: hidden; background: #f8fafc; }
.ai-tools-header {
  display: grid; grid-template-columns: 200px 1fr 1fr;
  padding: 10px 16px; border-bottom: 1px solid #e2e8f0;
  background: #f1f5f9; font-size: 12px; font-weight: 600; color: #475569;
}
.ai-tools-body { flex: 1; overflow-y: auto; padding: 12px 16px; }
.ai-tools-body::-webkit-scrollbar { width: 5px; }
.ai-tools-body::-webkit-scrollbar-track { background: #f1f5f9; }
.ai-tools-body::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 4px; }
.ai-tools-body::-webkit-scrollbar-thumb:hover { background: #94a3b8; }
.ai-tool-card {
  display: grid; grid-template-columns: 200px 1fr 1fr;
  gap: 12px; padding: 10px 12px; margin-bottom: 8px;
  background: #fff; border: 1px solid #e2e8f0; border-radius: 4px;
  font-size: 12px; align-items: start;
}
.ai-tool-card:hover { border-color: #4a80f0; box-shadow: 0 0 0 1px #4a80f04a; }
.ai-tool-name { font-family: ui-monospace, 'JetBrains Mono', monospace; color: #4a80f0; font-weight: 600; word-break: break-all; display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.ai-tool-perm { font-size: 10px; padding: 1px 6px; border-radius: 8px; flex-shrink: 0; white-space: nowrap; }
.ai-tool-perm.safe { background: #dcfce7; color: #15803d; }
.ai-tool-perm.warn { background: #ffedd5; color: #ea580c; }
.ai-tool-perm.confirm { background: #fee2e2; color: #b91c1c; }
.ai-tool-desc { color: #475569; line-height: 1.5; }
.ai-tool-example { background: #f1f5f9; padding: 6px 8px; border-radius: 3px; }
/* 未提供示例入参的占位（2026-09-29）：不再显示误导性的 '{}' */
.ai-tool-example-none { font-size: 11px; color: #94a3b8; }
.ai-tool-example code { font-family: ui-monospace, 'JetBrains Mono', monospace; font-size: 11px; color: #1e293b; word-break: break-all; }
.ai-tools-empty { padding: 60px 20px; text-align: center; color: #94a3b8; font-size: 13px; }

/* ===== 未签名外部工具启动告警弹窗（2026-09-19）===== */
.ai-extwarn-box {
  width: 560px; max-width: 94vw; max-height: 86vh; overflow-y: auto;
  background: #fff; border-radius: 8px; padding: 16px 18px;
  box-shadow: 0 12px 32px rgba(15, 23, 42, .22);
}
.ai-extwarn-title { display: flex; align-items: center; gap: 6px; font-size: 14px; font-weight: 600; color: #b91c1c; }
.ai-extwarn-sub { margin-top: 8px; font-size: 12px; color: #475569; line-height: 1.7; }
.ai-extwarn-list {
  max-height: 190px; overflow-y: auto; margin: 10px 0;
  border: 1px solid #fecaca; border-radius: 4px; padding: 6px 8px;
  display: flex; flex-direction: column; gap: 6px; background: #fffafa;
}
.ai-extwarn-row { display: flex; align-items: center; gap: 6px; font-size: 12px; cursor: pointer; }
.ai-extwarn-row code { font-family: ui-monospace, 'JetBrains Mono', monospace; color: #7f1d1d; }
.ai-extwarn-tag { font-size: 10px; padding: 1px 6px; border-radius: 8px; }
.ai-extwarn-tag.bad { background: #fee2e2; color: #b91c1c; }
.ai-extwarn-tag.unknown { background: #fef3c7; color: #b45309; }
.ai-extwarn-where { font-size: 11px; color: #94a3b8; margin-left: auto; }
.ai-extwarn-field { display: flex; flex-direction: column; gap: 4px; margin-bottom: 8px; }
.ai-extwarn-field label { font-size: 12px; color: #334155; }
.ai-extwarn-field label em { color: #dc2626; font-style: normal; }
.ai-extwarn-tip { font-size: 11px; color: #64748b; line-height: 1.6; margin: 6px 0 12px; }

/* ===== 新增 tab 内容容器（双进度条/工作流日志/场景结果/报告/禁止技能）===== */
.ai-new-tab-content {
  flex: 1;
  overflow-y: auto;
  padding: 16px;
  background: #f1f5f9;
}
/* 工作流思维导图容器（2026-09-16）：组件自己处理缩放/平移，外层**不能**滚动，
   否则滚轮会同时触发"滚动页面"与"缩放导图"两件事（体验冲突）。 */
.ai-workflow-mind {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
}

.ai-empty-state {
  flex: 1;
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding: 32px 16px;
  background: #f1f5f9;
}

/* ===== 任务报告重做（2026-09-13）=====
   目标：结论卡更像"报告摘要"，正文排版清晰，数据包/重放按钮精致化 */
.ai-report-body { padding-bottom: 24px; }
.ai-report-hint { margin-top: 8px; font-size: 12px; color: #94a3b8; }

/* 报告摘要卡 */
.ai-report-summary {
  background: linear-gradient(180deg, #f8fbff 0%, #ffffff 100%);
  border: 1px solid #e3ecf9; border-radius: 10px;
  padding: 14px 18px; margin: 4px 0 18px;
  box-shadow: 0 1px 2px rgba(15, 23, 42, .04);
}
.ai-report-titlebar { display: flex; align-items: center; gap: 10px; margin-bottom: 10px; }
.ai-report-title { font-size: 15px; font-weight: 700; color: #0f172a; }
.ai-report-triggertag {
  padding: 2px 9px; border-radius: 999px; font-size: 11.5px; font-weight: 600;
  background: #eef4ff; color: #2f6bd8; border: 1px solid #d6e6ff;
}
.ai-report-flex { flex: 1; }
.ai-report-exporthint { font-size: 11.5px; color: #b6c2d2; }
.ai-report-row { display: flex; gap: 12px; padding: 4px 0; font-size: 13px; align-items: flex-start; }
.ai-report-label { flex: 0 0 62px; color: #64748b; font-weight: 600; padding-top: 1px; }
.ai-report-value.risk-yes { color: #16a34a; font-weight: 700; }
.ai-report-value.risk-no { color: #b45309; font-weight: 700; }
.ai-report-row.ai-evidence { flex-direction: column; gap: 6px; }
.ai-report-row.ai-evidence pre {
  margin: 0; width: 100%; box-sizing: border-box;
  background: #f8fafc; border: 1px solid #e8eef5; border-left: 3px solid #4a80f0;
  border-radius: 8px; padding: 10px 12px; font-size: 12.5px; line-height: 1.65;
  color: #334155; white-space: pre-wrap; word-break: break-word;
  font-family: ui-monospace, Consolas, Monaco, monospace;
}

/* 报告正文排版增强 */
.ai-report-md {
  background: #fff; border: 1px solid #eef2f7; border-radius: 10px;
  padding: 16px 20px; margin-bottom: 16px;
}
.ai-report-md :deep(h1) {
  font-size: 17px; margin: 18px 0 10px; color: #0f172a;
  border-bottom: 1px solid #eef2f7; padding-bottom: 6px;
}
.ai-report-md :deep(h1:first-child) { margin-top: 0; }
.ai-report-md :deep(h2) {
  font-size: 15px; margin: 16px 0 8px; color: #0f172a;
  border-left: 3px solid #4a80f0; padding-left: 8px;
}
.ai-report-md :deep(h3) { font-size: 14px; margin: 12px 0 6px; color: #334155; }
.ai-report-md :deep(p) { margin: 7px 0; }
.ai-report-md :deep(ul) { margin: 7px 0 7px 22px; }
.ai-report-md :deep(li) { margin: 3px 0; }
.ai-report-md :deep(strong) { color: #0f172a; }
.ai-report-md :deep(.ai-md-code) {
  background: #0f172a; border-radius: 8px; padding: 11px 13px; overflow-x: auto;
}
.ai-report-md :deep(.ai-md-code code) {
  background: transparent; color: #e2e8f0; padding: 0; font-size: 12px; line-height: 1.7;
  white-space: pre-wrap; word-break: break-word;
}

/* HTTP 交互：行样式 + 精致重放按钮 */
.ai-exchange-box {
  border: 1px solid #eef2f7; border-radius: 10px; background: #fff;
  padding: 12px 16px; margin-top: 16px; overflow-y: auto; max-height: 42%;
}
.ai-exchange-header {
  font-weight: 700; font-size: 12.5px; margin-bottom: 8px; color: #0f172a;
  display: flex; align-items: center; gap: 6px;
}
.ai-exchange-header::before { content: ''; width: 3px; height: 13px; border-radius: 2px; background: #4a80f0; }
.ai-exchange-row {
  display: flex; align-items: center; gap: 8px; padding: 6px 2px;
  font-size: 11.5px; border-bottom: 1px dashed #f1f5f9;
}
.ai-exchange-row:last-child { border-bottom: none; }
.ai-exchange-row:hover { background: #fafcff; }
.ai-exchange-time { color: #94a3b8; font-family: monospace; font-size: 11px; }

.ai-replay-btn {
  display: inline-flex; align-items: center; gap: 4px;
  padding: 3px 11px; border-radius: 999px; cursor: pointer;
  border: 1px solid #b7d3ff; background: linear-gradient(180deg, #f5f9ff, #e8f1ff);
  color: #2f6bd8; font-size: 11.5px; font-weight: 600; line-height: 1.5;
  transition: all .15s ease; white-space: nowrap;
}
.ai-replay-btn:hover {
  background: linear-gradient(180deg, #4a80f0, #3b6fd8); color: #fff;
  border-color: #3b6fd8; box-shadow: 0 2px 6px rgba(74, 128, 240, .35);
  transform: translateY(-1px);
}
.ai-replay-btn:active { transform: translateY(0); box-shadow: none; }
.ai-replay-icon { font-size: 9px; line-height: 1; }

/* 报告右键导出菜单 */
.ai-report-menu {
  position: fixed; z-index: 4000; min-width: 190px;
  background: #fff; border: 1px solid #e2e8f0; border-radius: 8px;
  box-shadow: 0 8px 24px rgba(15, 23, 42, .16); padding: 5px;
}
.ai-report-menu-title {
  font-size: 11px; color: #94a3b8; padding: 5px 9px 6px;
  border-bottom: 1px solid #f1f5f9; margin-bottom: 4px;
}
.ai-report-menu-item {
  display: flex; align-items: center; gap: 8px; width: 100%;
  padding: 7px 9px; border: none; background: transparent; border-radius: 6px;
  font-size: 12.5px; color: #334155; cursor: pointer; text-align: left;
}
.ai-report-menu-item:hover { background: #f0f6ff; color: #2f6bd8; }
.ai-report-menu-item .k {
  display: inline-flex; align-items: center; justify-content: center;
  width: 18px; height: 18px; border-radius: 5px; font-size: 10px; font-weight: 700;
  background: #eef4ff; color: #2f6bd8;
}
.ai-report-menu-item .ext { margin-left: auto; color: #b6c2d2; font-size: 11px; }

/* 任务层「合并报告」按钮（2026-09-13） */
.ai-merge-btn {
  margin-left: 6px; padding: 1px 8px; border-radius: 999px; cursor: pointer;
  border: 1px solid #cfe0ff; background: #f3f8ff; color: #2f6bd8;
  font-size: 10.5px; font-weight: 600; line-height: 1.6; white-space: nowrap;
  transition: all .15s ease;
}
.ai-merge-btn:hover { background: #4a80f0; border-color: #4a80f0; color: #fff; }

/* ===== 工作流作用域（2026-09-17）：上级节点可选中，其下全部工作流进「工作流日志」 ===== */
/* 树上的作用域提示（点击任务/漏洞节点后该节点下全部会话的工作流都会进导图） */
.ai-flow-scope-hint {
  margin-left: 6px; padding: 0 7px; border-radius: 999px; white-space: nowrap;
  border: 1px dashed #cbd5e1; color: #94a3b8; font-size: 10px; line-height: 1.7;
}
.ai-flow-scope-hint.on { border-style: solid; border-color: #bfdbfe; background: #eff6ff; color: #1d4ed8; font-weight: 600; }
/* 作用域选中态的组头高亮（与展开态区分：此处是"选中"，不是"展开"） */
.ai-task-group-head.active, .ai-vuln-group-head.active { background: #eff6ff; }
/* 工作流页签的作用域说明条 */
.ai-flow-scope-bar {
  display: flex; align-items: center; gap: 8px; flex-shrink: 0;
  padding: 6px 12px; border-top: 1px solid #eef2f7; background: #f8fafc;
  font-size: 11.5px; color: #475569;
}
.ai-flow-scope-text { flex: 1; line-height: 1.6; }
/* 会话过程页签的作用域提示（事件流无法合并，引导到工作流日志） */
.ai-flow-scope-notice {
  flex-shrink: 0; margin: 8px 12px 0; padding: 7px 10px;
  border: 1px solid #bfdbfe; background: #eff6ff; border-radius: 8px;
  font-size: 11.5px; line-height: 1.7; color: #1d4ed8;
}

/* 隐藏思考时的"仍在推理"提示（2026-09-17）：中性为灰蓝，长时间静默转琥珀警告色。
   刻意做成"细条"而不是气泡：它不是会话内容，只是"没有内容可显示"的说明。 */
.ai-reasoning-hidden {
  display: flex; align-items: center; gap: 8px;
  margin: 8px 0 4px; padding: 6px 10px; border-radius: 8px;
  border: 1px dashed #c7d2fe; background: #f8faff;
  font-size: 11.5px; line-height: 1.6; color: #475569;
}
.ai-reasoning-hidden.is-warn { border-color: #fcd34d; background: #fffbeb; color: #92400e; }
.ai-rh-dot {
  flex: 0 0 auto; width: 7px; height: 7px; border-radius: 50%;
  background: #818cf8; animation: ai-rh-pulse 1.4s ease-in-out infinite;
}
.ai-reasoning-hidden.is-warn .ai-rh-dot { background: #f59e0b; }
@keyframes ai-rh-pulse {
  0%, 100% { opacity: .35; transform: scale(.85); }
  50% { opacity: 1; transform: scale(1.15); }
}
.ai-rh-text { word-break: break-all; }

/* 失败原因气泡（2026-09-14）：会话非正常结束时在事件流末尾展示原因 */
.ai-fail-bubble {
  margin: 10px 0 4px; padding: 10px 12px; border-radius: 10px;
  border: 1px solid #fecaca; background: #fef2f2;
}
.ai-fail-bubble-head {
  display: flex; align-items: flex-start; gap: 8px;
  font-weight: 600; color: #b91c1c; font-size: 12.5px; line-height: 1.6;
}
.ai-fail-bubble-ico {
  flex: 0 0 auto; width: 16px; height: 16px; border-radius: 50%;
  background: #dc2626; color: #fff; font-size: 11px; line-height: 16px; text-align: center;
}
.ai-fail-bubble-tip { margin-top: 6px; color: #b45309; font-size: 11.5px; line-height: 1.6; }
</style>
