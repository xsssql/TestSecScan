<!-- NewHostScanPanel.vue - 主机扫描面板（2026-10-24，tab 8300）
     2026-10-25 UI 升级：① 全量图标 SVG 化（模板卡按端口预设分型 layers/list/globe/sliders、
     标签删除/模板操作按钮配 SVG；SELECTED 角标改圆形对勾徽章）；
     ② 操作栏 sticky 常驻底部（保存任务/保存并开始/添加定时任务 滚动到任意位置均可见）；
     ③ 布局：三个 Tab 的分组框全部纵向通栏（同日废除 Tab1/Tab2 双栏——分组框独占一行，
     卡内多输入框由 hs-form-grid auto-fit 宽屏排一行、窄屏自动换行）。
     Tab1 任务配置（2026-10-25 改纵向通栏）：基本信息（名称/备注一行）→ 扫描目标/排除
                   （标签化输入，IP/IP段/网段/域名/URL 分色胶囊，支持粘贴多行；IP 段支持
                   192.168.1.1-192.168.1.48 与尾段简写 192.168.1.10-12）→
                   扫描配置（并发/超时/代理/优先级一行 + 随机分配节点开关与下拉）→ 模板卡片网格。
     Tab2 模板配置（2026-10-25 改纵向通栏，分组框不再两列并排；"主机扫描模板"下拉已删——本页即
                   模板配置，编辑对象由 Tab1 卡片/Tab3 列表选择，新建按钮开新模板）：模板管理
                   （新建/保存/另存/删除，描边按钮风）+ 扫描端口（预设切换自动填充清单到多行端口
                   表达式，custom 可编辑）+ 扫描方式 TCP·SYN / 存活探测 / 服务识别 / Web 指纹 +
                   弱口令尝试（10 服务 + 自定义用户名/密码字典）
     Tab3 模板列表（2026-10-25 新增）：卡片/列表双视图（仿漏洞模版面板风格）+ 搜索 + 悬浮操作
                   （应用/编辑/设默认/删除）；默认模板为 GUI 本地偏好（localStorage），新建任务自动选中
     保存走 MainGui/SaveTask（ScanCategory=host + HostScanConf），与 Web 任务同一任务体系。 -->
<template>
  <div class="hs-panel">
    <!-- 毛玻璃 Tab 分段器 -->
    <div class="hs-tabbar glass">
      <button class="hs-tab" :class="{ active: activeTab === 'task' }" @click="activeTab = 'task'">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h0a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h0a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v0a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>
        {{ $t('HostScan.TabTask') }}
      </button>
      <button class="hs-tab" :class="{ active: activeTab === 'template' }" @click="activeTab = 'template'">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/></svg>
        {{ $t('HostScan.TabTemplate') }}
      </button>
      <!-- 模板列表（2026-10-25）：卡片/列表双视图管理 + 默认模板标记（仿漏洞模版面板风格） -->
      <button class="hs-tab" :class="{ active: activeTab === 'tpllist' }" @click="activeTab = 'tpllist'">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="16" rx="2"/><line x1="3" y1="10" x2="21" y2="10"/><line x1="10" y1="4" x2="10" y2="10"/></svg>
        {{ $t('HostScan.TabTemplateList') }}
      </button>
    </div>

    <!-- ==================== Tab1 任务配置（2026-10-25 改纵向通栏：分组框独占一行；
              卡内多输入框走 hs-form-grid auto-fit 宽屏一行；操作栏 sticky 常驻底部） ==================== -->
    <div v-show="activeTab === 'task'" class="hs-tab-body hs-body-task">

      <!-- 基本信息 -->
      <div class="hs-card glass">
        <div class="hs-card-head">
          <div class="hs-card-icon"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg></div>
          <h3 class="hs-card-title">{{ $t('HostScan.TaskBasic') }}</h3>
        </div>
        <div class="hs-card-content">
          <div class="hs-form-grid">
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.TaskName') }}</label>
              <input v-model="hostConf.TaskName" type="text" class="hs-input" :placeholder="$t('HostScan.TaskNamePlaceholder')">
            </div>
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.TaskRemark') }}</label>
              <input v-model="hostConf.TaskRemark" type="text" class="hs-input" :placeholder="$t('HostScan.TaskRemarkPlaceholder')">
            </div>
          </div>
        </div>
      </div>

      <!-- 扫描目标（标签化） -->
      <div class="hs-card glass">
        <div class="hs-card-head">
          <div class="hs-card-icon"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="22" y1="12" x2="18" y2="12"/><line x1="6" y1="12" x2="2" y2="12"/><line x1="12" y1="6" x2="12" y2="2"/><line x1="12" y1="22" x2="12" y2="18"/></svg></div>
          <h3 class="hs-card-title">{{ $t('HostScan.Targets') }}</h3>
          <span v-if="hostConf.HostScanConf.Targets.length" class="hs-chip hs-chip-count">{{ $t('HostScan.TargetsCount', { n: hostConf.HostScanConf.Targets.length }) }}</span>
        </div>
        <div class="hs-card-content">
          <!-- 输入区：回车/逗号确认，支持粘贴多行批量展开 -->
          <div class="hs-tagbox">
            <div class="hs-taglist">
              <span v-for="(tg, i) in hostConf.HostScanConf.Targets" :key="'tg-' + i" class="hs-tag" :class="'hs-tag-' + tagTypeOf(tg)" :title="tg">
                <em class="hs-tag-type">{{ $t(tagTypeLabel(tg)) }}</em>
                <span class="hs-tag-text">{{ tg }}</span>
                <button class="hs-tag-x" @click="removeTarget(i)" :title="$t('common.delete')">
                  <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
                </button>
              </span>
              <input
                  v-model="targetInput"
                  type="text"
                  class="hs-tag-input"
                  :placeholder="hostConf.HostScanConf.Targets.length ? '' : $t('HostScan.TargetsAddPlaceholder')"
                  @keydown.enter.prevent="addTargets"
                  @keydown.,="addTargets"
                  @paste="onPasteTargets"
                  @blur="addTargets"
              >
            </div>
            <div class="hs-tagbar">
              <span class="hs-tagbar-hint">{{ $t('HostScan.TargetsHint') }}</span>
              <button v-if="hostConf.HostScanConf.Targets.length" class="hs-mini-btn" @click="hostConf.HostScanConf.Targets = []">{{ $t('HostScan.ClearAll') }}</button>
            </div>
          </div>

          <!-- 排除目标（标签化，可折叠） -->
          <div class="hs-exclude">
            <button class="hs-exclude-toggle" @click="showExclude = !showExclude">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" :style="{ transform: showExclude ? 'rotate(90deg)' : '' }"><polyline points="9 18 15 12 9 6"/></svg>
              {{ $t('HostScan.ExcludeTargets') }}
              <span v-if="hostConf.HostScanConf.ExcludeTargets.length" class="hs-chip hs-chip-count">{{ $t('HostScan.ExcludeCount', { n: hostConf.HostScanConf.ExcludeTargets.length }) }}</span>
            </button>
            <div v-show="showExclude" class="hs-tagbox">
              <div class="hs-taglist">
                <span v-for="(tg, i) in hostConf.HostScanConf.ExcludeTargets" :key="'ex-' + i" class="hs-tag hs-tag-exclude" :title="tg">
                  <span class="hs-tag-text">{{ tg }}</span>
                  <button class="hs-tag-x" @click="removeExclude(i)" :title="$t('common.delete')">
                    <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
                  </button>
                </span>
                <input
                    v-model="excludeInput"
                    type="text"
                    class="hs-tag-input"
                    :placeholder="hostConf.HostScanConf.ExcludeTargets.length ? '' : $t('HostScan.ExcludeAddPlaceholder')"
                    @keydown.enter.prevent="addExcludes"
                    @keydown.,="addExcludes"
                    @paste="onPasteExcludes"
                    @blur="addExcludes"
                >
              </div>
              <div class="hs-tagbar">
                <span class="hs-tagbar-hint">{{ $t('HostScan.ExcludeHint') }}</span>
                <button v-if="hostConf.HostScanConf.ExcludeTargets.length" class="hs-mini-btn" @click="hostConf.HostScanConf.ExcludeTargets = []">{{ $t('HostScan.ClearAll') }}</button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 扫描配置 + 节点 -->
      <div class="hs-card glass">
        <div class="hs-card-head">
          <div class="hs-card-icon"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg></div>
          <h3 class="hs-card-title">{{ $t('HostScan.ScanConfig') }}</h3>
        </div>
        <div class="hs-card-content">
          <div class="hs-form-grid">
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('common.maxConcurrencyCount') }}</label>
              <input v-model.number="hostConf.ScanConcurrency" type="number" min="1" max="100" class="hs-input">
            </div>
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('common.timeoutSeconds') }}</label>
              <input v-model.number="hostConf.Timeout" type="number" min="1" max="300" class="hs-input">
            </div>
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.Proxy') }}</label>
              <input v-model="hostConf.SecTestProxyAddress" type="text" class="hs-input" :placeholder="$t('HostScan.ProxyPlaceholder')">
            </div>
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('common.scanPriority') }}</label>
              <select v-model="hostConf.ScanPriority" class="hs-input">
                <option value="urgent">{{ $t('common.levelUrgent') }}</option>
                <option value="high">{{ $t('common.levelHigh') }}</option>
                <option value="medium">{{ $t('common.levelMedium') }}</option>
                <option value="low">{{ $t('common.levelLow') }}</option>
              </select>
            </div>
          </div>

          <!-- 节点选择：随机分配开关 + 下拉 -->
          <div class="hs-node-row">
            <label class="hs-switch" :class="{ on: randomNode }">
              <input v-model="randomNode" type="checkbox">
              <span class="hs-switch-track"><span class="hs-switch-dot"></span></span>
              <span class="hs-switch-text">
                {{ $t('HostScan.RandomAssignNode') }}
                <TipDot :tip="$t('HostScan.RandomAssignNodeHint')"/>
              </span>
            </label>
            <div class="hs-form-item hs-node-select" :class="{ disabled: randomNode }">
              <select v-model="hostConf.SelectedEngine" class="hs-input" :disabled="randomNode">
                <option value="">{{ $t('HostScan.ScanNodePick') }}</option>
                <option v-for="node in scanNodes" :key="node.UUID" :value="node.UUID">{{ node.NodeName }}</option>
              </select>
            </div>
          </div>
        </div>
      </div>

      <!-- 扫描模板（卡片网格，通栏；图标按端口预设分型：layers/list/globe/sliders） -->
      <div class="hs-card glass">
        <div class="hs-card-head">
          <div class="hs-card-icon"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z"/><polyline points="3.27 6.96 12 12.01 20.73 6.96"/><line x1="12" y1="22.08" x2="12" y2="12"/></svg></div>
          <h3 class="hs-card-title">{{ $t('HostScan.Template') }}</h3>
        </div>
        <div class="hs-card-content">
          <div class="hs-tpl-grid">
            <!-- 不使用模板 -->
            <div class="hs-tpl-card" :class="{ selected: selectedTemplateId === '' }" @click="selectedTemplateId = ''; applyTemplate()">
              <div class="hs-tpl-sel-mask" v-if="selectedTemplateId === ''"><span class="hs-tpl-check"><svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg></span></div>
              <div class="hs-tpl-head">
                <div class="hs-tpl-icon hs-tpl-icon-none">
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="4.93" y1="4.93" x2="19.07" y2="19.07"/></svg>
                </div>
                <div class="hs-tpl-name">{{ $t('HostScan.TemplateNone') }}</div>
              </div>
              <div class="hs-tpl-desc">{{ $t('HostScan.TemplateNoneDesc') }}</div>
            </div>
            <div v-for="tpl in templates" :key="tpl.Id" class="hs-tpl-card" :class="{ selected: String(tpl.Id) === selectedTemplateId }" @click="selectedTemplateId = String(tpl.Id); applyTemplate()">
              <div class="hs-tpl-sel-mask" v-if="String(tpl.Id) === selectedTemplateId"><span class="hs-tpl-check"><svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg></span></div>
              <div v-if="tpl.IsBuiltin" class="hs-tpl-builtin">{{ $t('HostScan.TemplateCardBuiltin') }}</div>
              <div class="hs-tpl-head">
                <div class="hs-tpl-icon" :class="'hs-tpl-icon-' + tpl.PortPreset">
                  <svg v-if="tpl.PortPreset === 'top100'" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/></svg>
                  <svg v-else-if="tpl.PortPreset === 'common'" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>
                  <svg v-else-if="tpl.PortPreset === 'all'" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
                  <svg v-else width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="1" y1="14" x2="7" y2="14"/><line x1="9" y1="8" x2="15" y2="8"/><line x1="17" y1="16" x2="23" y2="16"/></svg>
                </div>
                <div class="hs-tpl-name" :title="tplDisplayName(tpl)">{{ tplDisplayName(tpl) }}</div>
              </div>
              <div class="hs-tpl-desc" :title="tplDisplayRemark(tpl)">{{ tplDisplayRemark(tpl) }}</div>
              <div class="hs-tpl-meta">
                <span class="hs-chip hs-chip-preset">{{ $t(presetLabel(tpl.PortPreset)) }}</span>
                <span class="hs-chip" :class="tpl.ScanMode === 'syn' ? 'hs-chip-syn' : 'hs-chip-tcp'">{{ tpl.ScanMode.toUpperCase() }}</span>
                <span v-if="tpl.WeakBrute" class="hs-chip hs-chip-weak">{{ $t('HostScan.WeakBrute') }}</span>
                <span v-if="tpl.WebFingerprint" class="hs-chip hs-chip-fp">{{ $t('HostScan.WebFingerprint') }}</span>
              </div>
            </div>
          </div>
          <div class="hs-tpl-tip">{{ $t('HostScan.TemplateTip') }}</div>
        </div>
      </div>

      <!-- 底部常驻操作栏（sticky：滚动到任意位置三个按钮始终可见） -->
      <div class="hs-actions-bar">
        <button class="hs-btn hs-btn-save" :disabled="saving" @click="saveTask('SaveTask')">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg>
          {{ $t('common.save') }}
        </button>
        <button class="hs-btn hs-btn-start" :disabled="saving" @click="saveTask('SaveAndStartScan')">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><polygon points="5 3 19 12 5 21 5 3"/></svg>
          {{ $t('common.saveAndStart') }}
        </button>
        <button class="hs-btn hs-btn-sched" :disabled="saving" @click="openScheduleModal">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="18" rx="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/><line x1="12" y1="14" x2="12" y2="18"/><line x1="10" y1="16" x2="14" y2="16"/></svg>
          {{ $t('common.addScheduledTask') }}
        </button>
      </div>
    </div>

    <!-- ==================== Tab2 模板配置（2026-10-25 改纵向通栏：分组框不再并排两列；
              编辑对象由 Tab1 卡片/Tab3 模板列表选择，"主机扫描模板"下拉已删——本页即模板配置） ==================== -->
    <div v-show="activeTab === 'template'" class="hs-tab-body hs-body-tpl">

      <!-- 模板编辑（通栏） -->
      <div class="hs-card glass">
        <div class="hs-card-head">
          <div class="hs-card-icon"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg></div>
          <h3 class="hs-card-title">{{ $t('HostScan.TemplateManage') }}</h3>
          <span v-if="selectedTemplate" class="hs-chip hs-chip-count" :title="$t('HostScan.TemplateEditingChip')">{{ selectedTemplate ? tplDisplayName(selectedTemplate) : '' }}</span>
          <span v-else class="hs-chip hs-chip-newtpl">{{ $t('HostScan.TemplateNewBadge') }}</span>
          <!-- 语言切换（2026-11-07）：模板配置最顶部，切换「模板名/备注」的编辑语言。
               中文=基础列（模板主内容，必填）；英文=Languages.en（缺失时界面回退中文展示） -->
          <div class="hs-tpl-lang" :title="$t('HostScan.TemplateLangHint')">
            <label class="hs-label">{{ $t('HostScan.TemplateLang') }}</label>
            <select v-model="tplLang" class="hs-input hs-tpl-lang-select">
              <option value="cn">中文</option>
              <option value="en">English</option>
            </select>
          </div>
        </div>
        <div class="hs-card-content">
          <!-- 名称/备注一行（auto-fit 自动缩放）：内容随顶部语言下拉切换
               （cn 编辑基础列 Name/Remark；en 编辑 Languages.en） -->
          <div class="hs-form-grid">
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.TemplateName') }}<span class="hs-tpl-lang-tag">{{ tplLang === 'en' ? 'EN' : '中文' }}</span></label>
              <input v-model="draftLangName" type="text" class="hs-input"
                     :placeholder="tplLang === 'en' ? (templateDraft.Name || $t('HostScan.TemplateNamePlaceholder')) : $t('HostScan.TemplateNamePlaceholder')">
            </div>
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.TemplateRemark') }}<span class="hs-tpl-lang-tag">{{ tplLang === 'en' ? 'EN' : '中文' }}</span></label>
              <input v-model="draftLangRemark" type="text" class="hs-input" :placeholder="tplLang === 'en' ? templateDraft.Remark : ''">
            </div>
          </div>
          <!-- 按钮一行（wrap 自动缩放）：新建 / 保存 / 另存为 / 删除 -->
          <div class="hs-actions">
            <button class="hs-btn2 hs-btn2-secondary" @click="newTemplate">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
              {{ $t('HostScan.TemplateNew') }}
            </button>
            <button class="hs-btn2 hs-btn2-success" @click="saveTemplate(false)">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg>
              {{ $t('HostScan.TemplateSave') }}
            </button>
            <button class="hs-btn2 hs-btn2-primary" @click="saveTemplate(true)">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
              {{ $t('HostScan.TemplateSaveAs') }}
            </button>
            <button class="hs-btn2 hs-btn2-danger" :disabled="!selectedTemplateId" @click="deleteTemplate">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></svg>
              {{ $t('HostScan.TemplateDelete') }}
            </button>
          </div>
        </div>
      </div>

      <!-- 扫描端口（通栏） -->
      <div class="hs-card glass">
        <div class="hs-card-head">
          <div class="hs-card-icon"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg></div>
          <h3 class="hs-card-title">{{ $t('HostScan.PortConfig') }}</h3>
        </div>
        <div class="hs-card-content">
          <div class="hs-form-grid">
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.PortPreset') }}<TipDot :tip="$t('HostScan.PresetFillTip')"/></label>
              <select v-model="hostConf.HostScanConf.PortPreset" class="hs-input" @change="onPresetChange">
                <option value="top100">{{ $t('HostScan.PresetTop100') }}</option>
                <option value="top1000">{{ $t('HostScan.PresetTop1000') }}</option>
                <option value="common">{{ $t('HostScan.PresetCommon') }}</option>
                <option value="all">{{ $t('HostScan.PresetAll') }}</option>
                <option value="custom">{{ $t('HostScan.PresetCustom') }}</option>
              </select>
            </div>
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.PortWorkers') }}</label>
              <input v-model.number="hostConf.HostScanConf.PortWorkers" type="number" min="1" max="2000" class="hs-input">
            </div>
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.PortTimeout') }}</label>
              <input v-model.number="hostConf.HostScanConf.PortTimeout" type="number" min="1" max="30" class="hs-input">
            </div>
          </div>
          <!-- 端口表达式：多行 textarea（2026-10-25）；预设切换自动填充清单。
               2026-10-30 起任何预设下都可编辑：节点只在 custom 时按 Ports 执行，
               所以在预设态手改表达式会自动切到 custom 让编辑真正生效 -->
          <div class="hs-form-item">
            <label class="hs-label">{{ $t('HostScan.PortExpr') }}<TipDot :tip="$t('HostScan.PortExprTip')"/></label>
            <textarea v-model="hostConf.HostScanConf.Ports" class="hs-input hs-textarea hs-ports-area" rows="4"
                      @input="onPortsEdited" placeholder="80,443,1000-2000"></textarea>
          </div>
          <!-- 排除端口（2026-10-28）：对任何预设都生效，从最终端口清单剔除 -->
          <div class="hs-form-item">
            <label class="hs-label">{{ $t('HostScan.ExcludePorts') }}<TipDot :tip="$t('HostScan.ExcludePortsTip')"/></label>
            <textarea v-model="hostConf.HostScanConf.ExcludePorts" class="hs-input hs-textarea" rows="2"
                      :placeholder="$t('HostScan.ExcludePortsPh')"></textarea>
          </div>
        </div>
      </div>

      <!-- 扫描设置（通栏） -->
      <div class="hs-card glass">
        <div class="hs-card-head">
          <div class="hs-card-icon"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg></div>
          <h3 class="hs-card-title">{{ $t('HostScan.ScanModeConfig') }}</h3>
        </div>
        <div class="hs-card-content">
          <!-- 扫描方式 + 存活探测等开关同一行（2026-10-30 用户要求）：标签居左 → TCP/SYN 段选 → ping/ARP 等开关；窄屏自动换行 -->
          <div class="hs-switch-row">
            <span class="hs-inline-label">{{ $t('HostScan.ScanMode') }}<TipDot :tip="$t('HostScan.HintSyn')"/></span>
            <div class="hs-seg hs-seg-row">
              <button class="hs-seg-btn" :class="{ active: hostConf.HostScanConf.ScanMode === 'tcp' }" @click="hostConf.HostScanConf.ScanMode = 'tcp'">TCP Connect</button>
              <button class="hs-seg-btn" :class="{ active: hostConf.HostScanConf.ScanMode === 'syn' }" @click="hostConf.HostScanConf.ScanMode = 'syn'">SYN</button>
            </div>
            <label class="hs-switch" :class="{ on: hostConf.HostScanConf.PingBeforeScan }">
              <input v-model="hostConf.HostScanConf.PingBeforeScan" type="checkbox">
              <span class="hs-switch-track"><span class="hs-switch-dot"></span></span>
              <span class="hs-switch-text">{{ $t('HostScan.PingBeforeScan') }}</span>
            </label>
            <label class="hs-switch" :class="{ on: hostConf.HostScanConf.ARPDetect }">
              <input v-model="hostConf.HostScanConf.ARPDetect" type="checkbox">
              <span class="hs-switch-track"><span class="hs-switch-dot"></span></span>
              <span class="hs-switch-text">{{ $t('HostScan.ARPDetect') }}<TipDot :tip="$t('HostScan.ARPDetectHint')"/></span>
            </label>
            <label class="hs-switch" :class="{ on: hostConf.HostScanConf.ServiceDetect }">
              <input v-model="hostConf.HostScanConf.ServiceDetect" type="checkbox">
              <span class="hs-switch-track"><span class="hs-switch-dot"></span></span>
              <span class="hs-switch-text">{{ $t('HostScan.ServiceDetect') }}</span>
            </label>
            <label class="hs-switch" :class="{ on: hostConf.HostScanConf.WebFingerprint }">
              <input v-model="hostConf.HostScanConf.WebFingerprint" type="checkbox">
              <span class="hs-switch-track"><span class="hs-switch-dot"></span></span>
              <span class="hs-switch-text">{{ $t('HostScan.WebFingerprint') }}</span>
            </label>
            <label class="hs-switch" :class="{ on: hostConf.HostScanConf.UdpProbe }">
              <input v-model="hostConf.HostScanConf.UdpProbe" type="checkbox">
              <span class="hs-switch-track"><span class="hs-switch-dot"></span></span>
              <span class="hs-switch-text">{{ $t('HostScan.UdpProbe') }}<TipDot :tip="$t('HostScan.UdpProbeHint')"/></span>
            </label>
          </div>
          <!-- 探测参数（2026-10-28）：重试 / 两级发包限速 / SYN·ARP 收包超时；2026-10-30 改标签居左、输入框居右 -->
          <div class="hs-form-grid">
            <div class="hs-form-item-h">
              <label class="hs-label">{{ $t('HostScan.MaxRetries') }}<TipDot :tip="$t('HostScan.MaxRetriesHint')"/></label>
              <input v-model.number="hostConf.HostScanConf.MaxRetries" type="number" min="1" max="10" class="hs-input">
            </div>
            <div class="hs-form-item-h">
              <label class="hs-label">{{ $t('HostScan.NodeMaxPPS') }}<TipDot :tip="$t('HostScan.NodeMaxPPSHint')"/></label>
              <input v-model.number="hostConf.HostScanConf.NodeMaxPPS" type="number" min="1" max="1000000" class="hs-input">
            </div>
            <div class="hs-form-item-h">
              <label class="hs-label">{{ $t('HostScan.TaskMaxPPS') }}<TipDot :tip="$t('HostScan.TaskMaxPPSHint')"/></label>
              <input v-model.number="hostConf.HostScanConf.TaskMaxPPS" type="number" min="0" max="1000000" class="hs-input">
            </div>
            <div class="hs-form-item-h">
              <label class="hs-label">{{ $t('HostScan.ProbeTimeout') }}<TipDot :tip="$t('HostScan.ProbeTimeoutHint')"/></label>
              <input v-model.number="hostConf.HostScanConf.ProbeTimeout" type="number" min="1" max="300" class="hs-input">
            </div>
          </div>
        </div>
      </div>

      <!-- 弱口令 -->
      <div class="hs-card glass">
        <div class="hs-card-head">
          <div class="hs-card-icon"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg></div>
          <h3 class="hs-card-title">{{ $t('HostScan.WeakBrute') }}</h3>
          <!-- 总开关放标题右侧（2026-10-30 用户要求）：与组标题同一行，贴右对齐 -->
          <label class="hs-switch hs-head-switch" :class="{ on: hostConf.HostScanConf.WeakBrute }">
            <input v-model="hostConf.HostScanConf.WeakBrute" type="checkbox">
            <span class="hs-switch-track"><span class="hs-switch-dot"></span></span>
            <span class="hs-switch-text">{{ $t('HostScan.WeakEnable') }}</span>
          </label>
        </div>
        <div class="hs-card-content">
          <div class="hs-form-grid" :class="{ disabled: !hostConf.HostScanConf.WeakBrute }">
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.WeakConcurrency') }}</label>
              <input v-model.number="hostConf.HostScanConf.WeakConcurrency" type="number" min="1" max="200" class="hs-input" :disabled="!hostConf.HostScanConf.WeakBrute">
            </div>
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.WeakTimeout') }}</label>
              <input v-model.number="hostConf.HostScanConf.WeakTimeout" type="number" min="1" max="30" class="hs-input" :disabled="!hostConf.HostScanConf.WeakBrute">
            </div>
          </div>
          <div class="hs-svc-row">
            <label v-for="svc in weakServiceOptions" :key="svc.value" class="hs-svc" :class="{ on: hostConf.HostScanConf.WeakServices.includes(svc.value), disabled: !hostConf.HostScanConf.WeakBrute }">
              <input v-model="hostConf.HostScanConf.WeakServices" type="checkbox" :value="svc.value" :disabled="!hostConf.HostScanConf.WeakBrute">
              {{ $t(svc.label) }}
            </label>
          </div>
          <!-- 自定义弱口令字典（2026-10-25）：每行一条；两份都留空 = 节点内置精简字典。
               随任务保存进 HostScanConf，也可随模板保存（host_scan_template 两列） -->
          <div class="hs-dict-grid" :class="{ disabled: !hostConf.HostScanConf.WeakBrute }">
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.WeakUserDict') }}<TipDot :tip="$t('HostScan.WeakDictHint')"/></label>
              <textarea v-model="weakUserDictText" class="hs-input hs-textarea" rows="5"
                        :disabled="!hostConf.HostScanConf.WeakBrute"
                        :placeholder="$t('HostScan.WeakDictPh')"></textarea>
              <span class="hs-dict-count">{{ $t('HostScan.WeakDictCount', { n: hostConf.HostScanConf.WeakUserDict.length }) }}</span>
            </div>
            <div class="hs-form-item">
              <label class="hs-label">{{ $t('HostScan.WeakPassDict') }}</label>
              <textarea v-model="weakPassDictText" class="hs-input hs-textarea" rows="5"
                        :disabled="!hostConf.HostScanConf.WeakBrute"
                        :placeholder="$t('HostScan.WeakDictPh')"></textarea>
              <span class="hs-dict-count">{{ $t('HostScan.WeakDictCount', { n: hostConf.HostScanConf.WeakPassDict.length }) }}</span>
            </div>
          </div>
          <div class="hs-tagbar-hint hs-weak-note">{{ $t('HostScan.HintWeakScope') }}</div>
        </div>
      </div>
    </div>

    <!-- ==================== Tab3 模板列表（2026-10-25）：卡片/列表双视图 + 默认模板（仿漏洞模版风格） ==================== -->
    <div v-show="activeTab === 'tpllist'" class="hs-tab-body hs-body-tpllist">
      <div class="hs-card glass">
        <div class="hs-tpllist-toolbar">
          <input v-model="tplSearch" type="text" class="hs-input hs-tpllist-search"
                 :placeholder="$t('HostScan.TemplateSearchPh')" @keyup.enter="applyTplSearch">
          <button class="hs-btn2 hs-btn2-primary hs-tpllist-search-btn" :title="$t('common.Ph.search')" @click="applyTplSearch">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
            {{ $t('common.Ph.search') }}
          </button>
          <div class="hs-view-switch">
            <button class="hs-view-btn" :class="{ active: tplView === 'card' }" :title="$t('common.cardView')" @click="tplView = 'card'">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/></svg>
            </button>
            <button class="hs-view-btn" :class="{ active: tplView === 'list' }" :title="$t('common.tableView')" @click="tplView = 'list'">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>
            </button>
          </div>
        </div>

        <!-- 卡片视图（仿漏洞模版卡：图标水印风头部 + 徽章 + hover 操作遮罩） -->
        <div v-if="tplView === 'card'" class="hs-tpllist-grid">
          <div v-for="tpl in filteredTemplates" :key="tpl.Id"
               class="hs-tpllist-card" :class="{ selected: String(tpl.Id) === selectedTemplateId }">
            <div v-if="tpl.IsBuiltin" class="hs-tpl-builtin">{{ $t('HostScan.TemplateCardBuiltin') }}</div>
            <div v-if="isDefaultTpl(tpl)" class="hs-tpl-default">{{ $t('HostScan.DefaultBadge') }}</div>
            <div class="hs-tpllist-head">
              <div class="hs-tpl-icon" :class="'hs-tpl-icon-' + tpl.PortPreset">
                <svg v-if="tpl.PortPreset === 'top100'" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/></svg>
                <svg v-else-if="tpl.PortPreset === 'common'" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>
                <svg v-else-if="tpl.PortPreset === 'all'" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
                <svg v-else width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="1" y1="14" x2="7" y2="14"/><line x1="9" y1="8" x2="15" y2="8"/><line x1="17" y1="16" x2="23" y2="16"/></svg>
              </div>
              <div class="hs-tpl-name" :title="tplDisplayName(tpl)">{{ tplDisplayName(tpl) }}</div>
            </div>
            <div class="hs-tpl-desc" :title="tplDisplayRemark(tpl)">{{ tplDisplayRemark(tpl) || '—' }}</div>
            <div class="hs-tpl-meta">
              <span class="hs-chip hs-chip-preset">{{ $t(presetLabel(tpl.PortPreset)) }}</span>
              <span class="hs-chip" :class="tpl.ScanMode === 'syn' ? 'hs-chip-syn' : 'hs-chip-tcp'">{{ tpl.ScanMode.toUpperCase() }}</span>
              <span v-if="tpl.WeakBrute" class="hs-chip hs-chip-weak">{{ $t('HostScan.WeakBrute') }}</span>
              <span v-if="tpl.WebFingerprint" class="hs-chip hs-chip-fp">{{ $t('HostScan.WebFingerprint') }}</span>
            </div>
            <!-- hover 操作遮罩：应用 / 编辑 / 默认 / 删除 -->
            <div class="hs-tpllist-overlay">
              <div class="hs-overlay-actions">
                <button class="hs-overlay-btn hs-ov-apply" :title="$t('HostScan.TemplateApply')" @click="applyFromList(tpl)">
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>
                </button>
                <button class="hs-overlay-btn hs-ov-edit" :title="$t('common.edit')" @click="editFromList(tpl)">
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
                </button>
                <button class="hs-overlay-btn hs-ov-default" :title="isDefaultTpl(tpl) ? $t('HostScan.UnsetDefault') : $t('HostScan.SetDefault')" @click="toggleDefaultTpl(tpl)">
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>
                </button>
                <button class="hs-overlay-btn hs-ov-del" :title="$t('common.delete')" @click="deleteFromList(tpl)">
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></svg>
                </button>
              </div>
            </div>
          </div>
          <div v-if="!filteredTemplates.length" class="hs-tpllist-empty">{{ $t('HostScan.TemplateEmpty') }}</div>
        </div>

        <!-- 列表视图 -->
        <div v-else class="hs-tpllist-table-wrap">
          <table class="hs-tpllist-table">
            <thead>
            <tr>
              <th>{{ $t('HostScan.TemplateName') }}</th>
              <th>{{ $t('HostScan.TemplateRemark') }}</th>
              <th>{{ $t('HostScan.PortPreset') }}</th>
              <th>{{ $t('HostScan.ScanMode') }}</th>
              <th>{{ $t('HostScan.WeakBrute') }}</th>
              <th>{{ $t('HostScan.WebFingerprint') }}</th>
              <th>{{ $t('HostScan.DefaultCol') }}</th>
              <th class="col-actions">{{ $t('common.actions') }}</th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="tpl in filteredTemplates" :key="tpl.Id" :class="{ selected: String(tpl.Id) === selectedTemplateId }"
                style="cursor:pointer" @click="applyFromList(tpl)">
              <td><span class="hs-tpl-name">{{ tplDisplayName(tpl) }}</span><span v-if="tpl.IsBuiltin" class="hs-chip hs-chip-count" style="margin-left:6px">{{ $t('HostScan.TemplateCardBuiltin') }}</span></td>
              <td><span class="hs-tpllist-cell" :title="tplDisplayRemark(tpl)">{{ tplDisplayRemark(tpl) || '—' }}</span></td>
              <td>{{ $t(presetLabel(tpl.PortPreset)) }}</td>
              <td>{{ tpl.ScanMode.toUpperCase() }}</td>
              <td>{{ tpl.WeakBrute ? '✓' : '—' }}</td>
              <td>{{ tpl.WebFingerprint ? '✓' : '—' }}</td>
              <td>
                <button class="hs-mini-link" @click.stop="toggleDefaultTpl(tpl)">
                  {{ isDefaultTpl(tpl) ? $t('HostScan.UnsetDefault') : $t('HostScan.SetDefault') }}
                </button>
              </td>
              <td class="col-actions" @click.stop>
                <button class="hs-mini-link" @click="editFromList(tpl)">{{ $t('common.edit') }}</button>
                <button class="hs-mini-link hs-link-danger" @click="deleteFromList(tpl)">{{ $t('common.delete') }}</button>
              </td>
            </tr>
            <tr v-if="!filteredTemplates.length">
              <td colspan="8" class="hs-tpllist-empty">{{ $t('HostScan.TemplateEmpty') }}</td>
            </tr>
            </tbody>
          </table>
        </div>
        <div class="hs-tpl-tip">{{ $t('HostScan.TemplateListTip') }}</div>
      </div>
    </div>

    <!-- ==================== 定时任务弹窗（与新建Web任务同款逻辑） ==================== -->
    <div v-if="showScheduleModal" class="modal-overlay" @click="showScheduleModal = false">
      <div class="modal-container" @click.stop>
        <div class="modal-header">
          <h2 class="modal-title">{{ $t('common.configScheduledTask') }}</h2>
        </div>
        <div class="modal-body">
          <div class="hs-form-item">
            <div class="modern-radio-group">
              <label v-for="(label, key) in scheduleTypeLabels" :key="key"
                     :class="['radio-card', { active: hostConf.ScheduleTask.Type === key }]">
                <input type="radio" v-model="hostConf.ScheduleTask.Type" :value="key">
                <span>{{ label }}</span>
              </label>
            </div>
          </div>

          <div v-if="['once', 'monthly'].includes(hostConf.ScheduleTask.Type)" class="hs-form-item">
            <label class="hs-label">{{ $t('common.validity') }}</label>
            <div class="hs-sched-row">
              <ModernDateTimePicker v-model="hostConf.ScheduleTask.StartDate" mode="date" style="flex: 1" />
              <ModernDateTimePicker v-model="hostConf.ScheduleTask.EndDate" mode="date" style="flex: 1" />
            </div>
          </div>

          <div v-if="hostConf.ScheduleTask.Type === 'weekly'" class="hs-form-item">
            <label class="hs-label">{{ $t('common.repeatWeekly') }}</label>
            <div class="weekday-picker">
              <label v-for="(day, index) in weekdayLabels" :key="index"
                     :class="['weekday-dot', { active: hostConf.ScheduleTask.Weekdays.includes(index + 1) }]">
                <input type="checkbox" :value="index + 1" v-model="hostConf.ScheduleTask.Weekdays">
                {{ day }}
              </label>
            </div>
          </div>

          <div v-if="hostConf.ScheduleTask.Type === 'monthly'" class="hs-form-item">
            <label class="hs-label">{{ $t('common.runDate') }}</label>
            <div class="month-grid">
              <label v-for="d in 31" :key="d"
                     :class="['month-day', { active: hostConf.ScheduleTask.MonthDays.includes(d) }]">
                <input type="checkbox" :value="d" v-model="hostConf.ScheduleTask.MonthDays">
                {{ d }}
              </label>
            </div>
          </div>

          <div class="hs-form-item">
            <label class="hs-label">{{ $t('common.runTimeRange') }}</label>
            <div class="hs-sched-row">
              <ModernDateTimePicker v-model="hostConf.ScheduleTask.StartTime" mode="time" style="flex: 1" />
              <ModernDateTimePicker v-model="hostConf.ScheduleTask.EndTime" mode="time" style="flex: 1" />
            </div>
          </div>

          <div v-if="hostConf.ScheduleTask.Type === 'interval'" class="hs-form-item">
            <label class="hs-label">{{ $t('HostScan.IntervalEvery') }}</label>
            <div class="hs-sched-row">
              <input v-model.number="hostConf.ScheduleTask.IntervalValue" type="number" min="1" class="hs-input">
              <select v-model="hostConf.ScheduleTask.IntervalUnit" class="hs-input">
                <option value="days">{{ $t('TaskSettings4Tab.UnitDay') }}</option>
                <option value="weeks">{{ $t('TaskSettings4Tab.UnitWeek') }}</option>
                <option value="months">{{ $t('TaskSettings4Tab.UnitMonth') }}</option>
              </select>
            </div>
          </div>
        </div>
        <div class="modal-footer">
          <button class="hs-btn hs-btn-plain" @click="showScheduleModal = false">{{ $t('common.cancel') }}</button>
          <button class="hs-btn hs-btn-sched" @click="confirmSchedule">{{ $t('common.ok') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
import TipDot from '@/components/common/TipDot.vue'
// 统一自绘日期/时间选择器（2026-10-28，3.852）：与 Web 任务定时窗口同模版
import ModernDateTimePicker from '@/components/common/ModernDateTimePicker.vue'
import type { HostScanTemplate, ScanNode, TcpMessage } from '@/components/type/WebTaskType'
import { ScanCategoryHost } from '@/components/type/WebTaskType'
// 模板共享工具（2026-10-25，见 CLAUDE.md 3.813）：默认模板偏好/模板展开/端口预览/字典清洗
// 与新建 Web 任务高级设置的「主机扫描」开关共用同一实现
import {
    readDefaultHostTplId,
    resolveDefaultHostTplId,
    writeDefaultHostTplId,
    fillHostPortsPreview,
    splitDictLines,
    applyHostTemplate,
    parseHostTplLangs,
    hostTplName as tplDisplayNameImpl,
    hostTplRemark as tplDisplayRemarkImpl,
    buildHostTplLangs,
    HOST_SCAN_DEFAULT_TPL_CHANGED_EVENT,
    WEAK_USER_DICT_DEFAULT,
    WEAK_PASS_DICT_DEFAULT,
} from '@/components/js/utils/hostScanTemplate'
import { eventBus } from '@/components/js/utils/eventBus'

const { t, locale } = useI18n()

const props = defineProps<{
  editTaskData?: Record<string, unknown> | null
}>()

const emit = defineEmits<{
  (e: 'closeEditTask', taskIde: string): void
}>()

const activeTab = ref<string>('task')
const saving = ref<boolean>(false)
const showScheduleModal = ref<boolean>(false)
const showExclude = ref<boolean>(false)

// ── 随机分配节点（显式开关；开=不选节点，与新建Web任务 RandomAssignScanNode 同语义）──
const randomNode = ref<boolean>(true)

// ── 标签化输入的暂存输入框 ──
const targetInput = ref<string>('')
const excludeInput = ref<string>('')

// ── 主机任务统一配置对象（保存时平铺进 SaveTask.Data）──
const hostConf = reactive({
  TaskIde: '',
  EditMode: false,
  TaskName: '',
  TaskRemark: '',
  TaskType: 'normal',
  TaskStatus: 0,
  SpecialFlag: 'user',
  ScheduleTask: {
    Type: 'daily', StartDate: '', EndDate: '', StartTime: '00:00', EndTime: '23:59',
    Weekdays: [] as number[], MonthDays: [] as number[], IntervalValue: 1, IntervalUnit: 'days',
  },
  ScanCategory: ScanCategoryHost,
  SelectedEngine: '',
  ScanConcurrency: 10,
  Timeout: 10,
  SecTestProxyAddress: '',
  EnablePocScan: false,
  ScanPriority: 'medium',
  HostScanConf: {
    Targets: [] as string[],
    ExcludeTargets: [] as string[],
    TemplateIde: '',
    PortPreset: 'top100',
    Ports: '',
    ExcludePorts: '',
    ScanMode: 'tcp',
    PingBeforeScan: true,
    ARPDetect: false,
    MaxRetries: 2,
    NodeMaxPPS: 8000,
    TaskMaxPPS: 0,
    ProbeTimeout: 15,
    UdpProbe: false,
    ServiceDetect: true,
    WebFingerprint: false,
    WeakBrute: false,
    WeakServices: [] as string[],
    // 弱口令字典预填常见值（2026-10-30，见 CLAUDE.md 3.889）：新建任务/新模板开箱即有，
    // 用户可增删；清空保存仍回落节点内置精简字典（WeakDictHint 口径不变）
    WeakUserDict: [...WEAK_USER_DICT_DEFAULT],
    WeakPassDict: [...WEAK_PASS_DICT_DEFAULT],
    WeakConcurrency: 20,
    WeakTimeout: 3,
    PortWorkers: 500,
    PortTimeout: 2,
  },
})

// ── 弱口令自定义字典（2026-10-25）：textarea ↔ string[] 双向桥 ──
// 每行一条；清洗逻辑 splitDictLines 已抽到共享模块 hostScanTemplate.ts（与控制器同口径 2048/128）。

const weakUserDictText = computed<string>({
  get: () => hostConf.HostScanConf.WeakUserDict.join('\n'),
  set: (v: string) => { hostConf.HostScanConf.WeakUserDict = splitDictLines(v) },
})
const weakPassDictText = computed<string>({
  get: () => hostConf.HostScanConf.WeakPassDict.join('\n'),
  set: (v: string) => { hostConf.HostScanConf.WeakPassDict = splitDictLines(v) },
})

// ── 标签化输入：拆分（支持粘贴多行 / 逗号 / 分号 / 空白分隔）、trim、去空、去重 ──
function splitTagInput(raw: string): string[] {
  return raw
      .split(/[\n\r,;\t]+/)
      .map(s => s.trim())
      .filter(Boolean)
}

function appendTags(list: 'Targets' | 'ExcludeTargets', raw: string): void {
  const items = splitTagInput(raw)
  if (!items.length) return
  const arr = hostConf.HostScanConf[list]
  const seen = new Set(arr)
  for (const it of items) {
    if (!seen.has(it)) {
      arr.push(it)
      seen.add(it)
    }
  }
}

function addTargets(): void {
  appendTags('Targets', targetInput.value)
  targetInput.value = ''
}
function addExcludes(): void {
  appendTags('ExcludeTargets', excludeInput.value)
  excludeInput.value = ''
}
function removeTarget(i: number): void { hostConf.HostScanConf.Targets.splice(i, 1) }
function removeExclude(i: number): void { hostConf.HostScanConf.ExcludeTargets.splice(i, 1) }

// 粘贴多行：nextTick 处理（v-model 已带上粘贴内容）
function onPasteTargets(): void { setTimeout(() => { addTargets(); targetInput.value = '' }, 0) }
function onPasteExcludes(): void { setTimeout(() => { addExcludes(); excludeInput.value = '' }, 0) }

// ── 目标类型识别（标签配色 + 类型徽标；与节点端 hostFromInput/parseHostIPRange 的分类口径一致）──
const IPV4_RE = /^(\d{1,3}\.){3}\d{1,3}$/
// IP 段：完整 A.B.C.D-E.F.G.H 或尾段简写 A.B.C.D-N（与节点端 parseHostIPRange 同规则）
const IPV4_RANGE_RE = /^(\d{1,3}\.){3}\d{1,3}-(\d{1,3}\.){3}\d{1,3}$/
const IPV4_TAIL_RANGE_RE = /^(\d{1,3}\.){3}\d{1,3}-\d{1,3}$/
function tagTypeOf(v: string): 'url' | 'cidr' | 'range' | 'ip' | 'domain' {
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(v)) return 'url'
  if (v.includes('/')) return 'cidr'
  if (IPV4_RANGE_RE.test(v) || IPV4_TAIL_RANGE_RE.test(v)) return 'range'
  if (IPV4_RE.test(v)) return 'ip'
  return 'domain'
}
function tagTypeLabel(v: string): string {
  return 'HostScan.TagType.' + tagTypeOf(v).charAt(0).toUpperCase() + tagTypeOf(v).slice(1)
}

// ── 模板 ──
const templates = ref<HostScanTemplate[]>([])
const selectedTemplateId = ref<string>('')
const selectedTemplate = computed<HostScanTemplate | null>(
  () => templates.value.find(tpl => String(tpl.Id) === selectedTemplateId.value) ?? null)
const templateDraft = reactive({ Name: '', Remark: '' })

// ── 模板多语言（2026-11-07）：模板配置顶部语言下拉 + 按语言编辑/显示 ──
// 数据模型与控制器同构：基础列 Name/Remark=中文主内容（必填、唯一键）；Languages JSON=英文文案。
const tplLang = ref<'cn' | 'en'>('cn')               // 当前编辑语言（切模板/新建时保留用户选择）
const tplLangsEn = reactive({ Name: '', Remark: '' }) // en 文案草稿（cn 直接走 templateDraft）

/** 当前语言下的「模板名/备注」编辑视图：cn ↔ 基础列，en ↔ Languages.en 草稿 */
const draftLangName = computed<string>({
  get: () => (tplLang.value === 'en' ? tplLangsEn.Name : templateDraft.Name),
  set: (v: string) => {
    if (tplLang.value === 'en') tplLangsEn.Name = v
    else templateDraft.Name = v
  },
})
const draftLangRemark = computed<string>({
  get: () => (tplLang.value === 'en' ? tplLangsEn.Remark : templateDraft.Remark),
  set: (v: string) => {
    if (tplLang.value === 'en') tplLangsEn.Remark = v
    else templateDraft.Remark = v
  },
})

/** 从模板把 en 文案装进草稿（无 en 或坏 JSON 得空串，由用户补填） */
function loadTplLangsEn(tpl: HostScanTemplate | null): void {
  const en = tpl ? parseHostTplLangs(tpl.Languages).en : undefined
  tplLangsEn.Name = en?.Name || ''
  tplLangsEn.Remark = en?.Remark || ''
}

/** 显示名/备注：按界面语言取 Languages 对应项，缺失回退中文基础列（Tab1 卡片/Tab3 列表/搜索/提示共用） */
function tplDisplayName(tpl: HostScanTemplate): string {
  return tplDisplayNameImpl(tpl, locale.value)
}
function tplDisplayRemark(tpl: HostScanTemplate): string {
  return tplDisplayRemarkImpl(tpl, locale.value)
}

const scanNodes = ref<ScanNode[]>([])

// ── 模板列表 tab（2026-10-25）：视图切换 + 搜索 + 默认模板（GUI 本地偏好） ──
const tplView = ref<'card' | 'list'>('card')
const tplSearch = ref<string>('')        // 输入框（回车/点按钮才生效）
const tplSearchApplied = ref<string>('') // 已应用的关键字（2026-10-27：搜索按钮语义化）
const defaultTplId = ref<string>(readDefaultHostTplId())

const filteredTemplates = computed<HostScanTemplate[]>(() => {
  const kw = tplSearchApplied.value.trim().toLowerCase()
  if (!kw) return templates.value
  // 关键字同时匹配中英文案（2026-11-07）：英文界面下用英文名/备注也能搜到
  return templates.value.filter(tpl => {
    const en = parseHostTplLangs(tpl.Languages).en
    return [tpl.Name, tpl.Remark, en?.Name, en?.Remark]
        .some(v => (v || '').toLowerCase().includes(kw))
  })
})

/** 应用搜索（搜索按钮 / 回车触发） */
function applyTplSearch(): void {
  tplSearchApplied.value = tplSearch.value
}

// 切到模板列表 tab 自动刷新（2026-10-27 用户需求：离开期间的模板增删在切回瞬间可见）
watch(activeTab, (tab: string) => {
  if (tab === 'tpllist') loadTemplates()
})

function isDefaultTpl(tpl: HostScanTemplate): boolean {
  return String(tpl.Id) === defaultTplId.value
}

// toggleDefaultTpl 设/取消默认模板：GUI 本地偏好（localStorage），新建任务时自动应用。
// 2026-10-28：写偏好后广播事件——新建 Web 任务面板（v-show 常驻挂载）靠它即时刷新
// 「主机扫描」开关可用性，否则必须重启 GUI 才能生效（用户报障点）。
function toggleDefaultTpl(tpl: HostScanTemplate): void {
  defaultTplId.value = isDefaultTpl(tpl) ? '' : String(tpl.Id)
  writeDefaultHostTplId(defaultTplId.value)
  eventBus.emit(HOST_SCAN_DEFAULT_TPL_CHANGED_EVENT)
}

// applyFromList 模板列表里点卡片：选为当前任务模板并应用
function applyFromList(tpl: HostScanTemplate): void {
  selectedTemplateId.value = String(tpl.Id)
  applyTemplate()
  $alert.info(t('HostScan.TabTemplateList'), t('HostScan.TemplateApplied', { name: tplDisplayName(tpl) }), 2500)
}

// editFromList 进模板配置 tab 编辑该模板
function editFromList(tpl: HostScanTemplate): void {
  selectedTemplateId.value = String(tpl.Id)
  applyTemplate()
  activeTab.value = 'template'
}

// deleteFromList 删除（与模板管理同一指令）
function deleteFromList(tpl: HostScanTemplate): void {
  selectedTemplateId.value = String(tpl.Id)
  deleteTemplate()
}

// newTemplate 开始配置新模板：清编辑态（保存时 Id=0 即新增；多语言草稿一并清空）
function newTemplate(): void {
  selectedTemplateId.value = ''
  templateDraft.Name = ''
  templateDraft.Remark = ''
  tplLangsEn.Name = ''
  tplLangsEn.Remark = ''
}

const weakServiceOptions = [
  { value: 'redis', label: 'HostScan.WeakSvc.Redis' },
  { value: 'ftp', label: 'HostScan.WeakSvc.Ftp' },
  { value: 'ssh', label: 'HostScan.WeakSvc.Ssh' },
  { value: 'mysql', label: 'HostScan.WeakSvc.MySQL' },
  { value: 'postgresql', label: 'HostScan.WeakSvc.PostgreSQL' },
  { value: 'telnet', label: 'HostScan.WeakSvc.Telnet' },
  { value: 'snmp', label: 'HostScan.WeakSvc.SNMP' },
  { value: 'mongodb', label: 'HostScan.WeakSvc.MongoDB' },
  { value: 'memcached', label: 'HostScan.WeakSvc.Memcached' },
  { value: 'httpbasic', label: 'HostScan.WeakSvc.HTTPBasic' },
]

// 全部可凭据爆破的服务（deep 档默认全开；mongodb/memcached 由未授权探测覆盖也随 deep 打开）

// ── 端口预设清单与预设填充（fillHostPortsPreview）已抽到共享模块 hostScanTemplate.ts
//    （与节点端 hostTop100/hostCommonExtra 镜像；新建 Web 任务的主机扫描开关共用）──

// onPresetChange 切换端口预设：把对应清单填入端口表达式（textarea 多行换行便于阅读），
// 便于预览与在清单基础上微调
function onPresetChange(): void {
  fillHostPortsPreview(hostConf.HostScanConf)
}

// onPortsEdited 手改端口表达式（2026-10-30）：预设模式下节点按预设清单执行、Ports 不参与，
// 手改即自动切到 custom 让编辑生效。select 的 @change 只响应用户操作，这里赋值不会触发回填
function onPortsEdited(): void {
  if (hostConf.HostScanConf.PortPreset !== 'custom') {
    hostConf.HostScanConf.PortPreset = 'custom'
  }
}

function presetLabel(preset: string): string {
  switch (preset) {
    case 'top100': return 'HostScan.PresetTop100'
    case 'top1000': return 'HostScan.PresetTop1000'
    case 'common': return 'HostScan.PresetCommon'
    case 'all': return 'HostScan.PresetAll'
    default: return 'HostScan.PresetCustom'
  }
}

const scheduleTypeLabels = computed<Record<string, string>>(() => ({
  once: t('TaskSettings4Tab.CycleOnce'),
  daily: t('TaskSettings4Tab.CycleEveryDay'),
  weekly: t('TaskSettings4Tab.CycleEveryWeek'),
  monthly: t('TaskSettings4Tab.CycleEveryMonth'),
  interval: t('TaskSettings4Tab.CycleInterval'),
}))
const weekdayLabels = computed<string[]>(() => [
  t('TaskSettings4Tab.Mon'), t('TaskSettings4Tab.Tue'), t('TaskSettings4Tab.Wed'), t('TaskSettings4Tab.Thu'),
  t('TaskSettings4Tab.Fri'), t('TaskSettings4Tab.Sat'), t('TaskSettings4Tab.Sun'),
])

// ── 模板应用 / 管理 ──
function applyTemplate(): void {
  const tpl = selectedTemplate.value
  if (!tpl) {
    hostConf.HostScanConf.TemplateIde = ''
    return
  }
  // 字段展开逻辑抽到共享模块（新建 Web 任务的主机扫描开关复用同一实现）
  applyHostTemplate(hostConf.HostScanConf, tpl)
  templateDraft.Name = tpl.Name
  templateDraft.Remark = tpl.Remark
  loadTplLangsEn(tpl) // en 文案草稿随模板装载（2026-11-07）
}

function loadTemplates(): void {
  window.api?.TcpSend('MainGui', 'GetHostScanTemplateList', '', '',
    JSON.stringify({ CommandA: 'GetHostScanTemplateList', Data: {} }))
}

// 数字输入框清空时 v-model.number 会留下空串，JSON 化后控制器 Unmarshal 到 int 会失败；
// 保存前统一按节点/控制器同口径钳制（2026-10-28 新增探测参数一并纳入）。
function normalizeHostScanNumbers(): void {
  const hs = hostConf.HostScanConf
  const num = (v: unknown, def: number, min: number, max: number): number => {
    const n = typeof v === 'number' ? v : parseInt(String(v), 10)
    if (!Number.isFinite(n)) return def
    return Math.min(max, Math.max(min, n))
  }
  hs.MaxRetries = num(hs.MaxRetries, 2, 1, 10)
  hs.NodeMaxPPS = num(hs.NodeMaxPPS, 8000, 1, 1000000)
  hs.TaskMaxPPS = num(hs.TaskMaxPPS, 0, 0, 1000000)
  hs.ProbeTimeout = num(hs.ProbeTimeout, 15, 1, 300)
  hs.PortWorkers = num(hs.PortWorkers, 500, 1, 2000)
  hs.PortTimeout = num(hs.PortTimeout, 2, 1, 30)
  hs.WeakConcurrency = num(hs.WeakConcurrency, 20, 1, 200)
  hs.WeakTimeout = num(hs.WeakTimeout, 3, 1, 30)
}

function saveTemplate(saveAsNew: boolean): void {
  const hs = hostConf.HostScanConf
  normalizeHostScanNumbers()
  const tplId = saveAsNew ? 0 : (selectedTemplate.value?.Id ?? 0)
  const name = (templateDraft.Name || '').trim()
  if (!name) {
    $alert.warning(t('HostScan.TemplateManage'), t('HostScan.HintTemplateNameRequired'), 4000)
    return
  }
  if (hs.PortPreset === 'custom' && !hs.Ports.trim()) {
    $alert.warning(t('HostScan.TemplateManage'), t('HostScan.HintPortsRequired'), 4000)
    return
  }
  const payload = {
    Id: tplId,
    Name: name,
    Remark: templateDraft.Remark || '',
    Languages: buildHostTplLangs(tplLangsEn), // en 文案（两项全空=不落 JSON，2026-11-07）
    PortPreset: hs.PortPreset,
    Ports: hs.Ports,
    ExcludePorts: hs.ExcludePorts,
    ScanMode: hs.ScanMode,
    PingBeforeScan: hs.PingBeforeScan,
    ARPDetect: hs.ARPDetect,
    MaxRetries: hs.MaxRetries,
    NodeMaxPPS: hs.NodeMaxPPS,
    TaskMaxPPS: hs.TaskMaxPPS,
    ProbeTimeout: hs.ProbeTimeout,
    ServiceDetect: hs.ServiceDetect,
    WebFingerprint: hs.WebFingerprint,
    WeakBrute: hs.WeakBrute,
    WeakServices: JSON.stringify(hs.WeakServices),
    WeakUserDict: hs.WeakUserDict.join('\n'),
    WeakPassDict: hs.WeakPassDict.join('\n'),
    WeakConcurrency: hs.WeakConcurrency,
    WeakTimeout: hs.WeakTimeout,
    PortWorkers: hs.PortWorkers,
    PortTimeout: hs.PortTimeout,
    IsBuiltin: false,
  }
  window.api?.TcpSend('MainGui', 'SaveHostScanTemplate', '', '',
    JSON.stringify({ CommandA: 'SaveHostScanTemplate', Data: payload }))
}

function deleteTemplate(): void {
  const tpl = selectedTemplate.value
  if (!tpl) return
  window.api?.TcpSend('MainGui', 'DelHostScanTemplate', '', '',
    JSON.stringify({ CommandA: 'DelHostScanTemplate', Data: { Id: tpl.Id } }))
}

// ── 定时任务（与新建Web任务 TaskSettings4Tab 同款清洗逻辑）──
function normalizeScheduleTask(): void {
  const task = hostConf.ScheduleTask
  switch (task.Type) {
    case 'once':
    case 'daily':
      task.Weekdays = []
      task.MonthDays = []
      if (task.Type === 'daily') { task.StartDate = ''; task.EndDate = '' }
      break
    case 'weekly':
      task.StartDate = ''
      task.EndDate = ''
      task.MonthDays = []
      break
    case 'monthly':
      task.Weekdays = []
      break
    case 'interval':
      task.Weekdays = []
      task.MonthDays = []
      if (!task.IntervalUnit) task.IntervalUnit = 'days'
      if (!task.IntervalValue || task.IntervalValue < 1) task.IntervalValue = 1
      break
    default:
      task.Weekdays = []
      task.MonthDays = []
  }
}

function openScheduleModal(): void {
  showScheduleModal.value = true
}

async function confirmSchedule(): Promise<void> {
  normalizeScheduleTask()
  const confirmed = await $alert.confirm('Save Task', t('common.writeRiskWarning'), {
    type: 'error', confirmText: t('common.ok'),
  })
  if (confirmed) {
    hostConf.TaskType = 'scheduled'
    hostConf.SpecialFlag = 'check'
    saveTask('SaveScheduledTask')
    showScheduleModal.value = false
  }
}

// ── 保存任务（复用 Web 任务 SaveTask 链路，ScanCategory=host）──
async function saveTask(actionType: string): Promise<void> {
  if (saving.value) return
  const hs = hostConf.HostScanConf
  normalizeHostScanNumbers()
  if (!hs.Targets.length) {
    $alert.warning(t('HostScan.TabTask'), t('HostScan.HintTargetsRequired'), 4000)
    return
  }
  if (!hostConf.TaskName.trim()) {
    $alert.warning(t('HostScan.TabTask'), t('HostScan.HintTaskNameRequired'), 4000)
    return
  }
  if (hs.PortPreset === 'custom' && !hs.Ports.trim()) {
    $alert.warning(t('HostScan.TabTask'), t('HostScan.HintPortsRequired'), 4000)
    return
  }
  if (!randomNode.value && !hostConf.SelectedEngine) {
    $alert.warning(t('HostScan.TabTask'), t('HostScan.HintNodeRequired'), 4000)
    return
  }
  hs.TemplateIde = selectedTemplateId.value || ''

  if (actionType === 'SaveAndStartScan') {
    hostConf.TaskType = 'normal'
    hostConf.TaskStatus = 5 // 正在排队
    hostConf.SpecialFlag = 'user'
  } else if (actionType === 'SaveTask') {
    hostConf.TaskType = 'normal'
    hostConf.TaskStatus = 0
    hostConf.SpecialFlag = 'user'
  }
  // 定时任务（SaveScheduledTask）由 confirmSchedule 预先置 TaskType/SpecialFlag

  // 随机分配：开=清空引擎选择（控制器按空引擎=任意节点拉取）
  const selectedEngine = randomNode.value ? '' : hostConf.SelectedEngine

  saving.value = true
  setTimeout(() => { saving.value = false }, 8000) // 回执兜底解锁

  const payload = {
    CommandA: 'SaveTask',
    Data: {
      TaskIde: hostConf.TaskIde,
      EditMode: hostConf.EditMode,
      TaskName: hostConf.TaskName.trim(),
      TaskRemark: hostConf.TaskRemark || '',
      TaskType: hostConf.TaskType,
      TaskStatus: hostConf.TaskStatus,
      SpecialFlag: hostConf.SpecialFlag,
      ScheduleTask: hostConf.ScheduleTask,
      ScanCategory: hostConf.ScanCategory,
      HostScanConf: { ...hs },
      SelectedEngine: selectedEngine,
      RandomAssignScanNode: randomNode.value,
      ScanConcurrency: hostConf.ScanConcurrency,
      Timeout: hostConf.Timeout,
      SecTestProxyAddress: hostConf.SecTestProxyAddress,
      EnablePocScan: false,
      ScanPriority: hostConf.ScanPriority,
      _action: actionType,
      CreateTime: new Date().toISOString(),
      // 与 Web 任务保存对齐的瘦身：显示数据不入任务配置
      ScanNodeArr: [],
    },
  }
  await window.api?.TcpSend('MainGui', 'SaveTask', selectedEngine, '', JSON.stringify(payload))
}

// ── 编辑模式回填 ──
function fillFromEditTask(task: Record<string, unknown>): void {
  hostConf.TaskIde = (task.TaskIde as string) ?? ''
  hostConf.EditMode = true
  hostConf.TaskName = (task.TaskName as string) ?? ''
  hostConf.TaskRemark = (task.TaskRemark as string) ?? ''
  hostConf.TaskType = (task.TaskType as string) ?? 'normal'
  hostConf.TaskStatus = (task.TaskStatus as number) ?? 0
  hostConf.SelectedEngine = (task.SelectedEngine as string) ?? ''
  hostConf.ScanConcurrency = (task.ScanConcurrency as number) ?? 10
  hostConf.Timeout = (task.Timeout as number) ?? 10
  hostConf.SecTestProxyAddress = (task.SecTestProxyAddress as string) ?? ''
  // 有显式引擎选择 → 关随机分配；否则维持随机（与新建Web任务 RandomAssignScanNode 同口径）
  randomNode.value = hostConf.SelectedEngine === ''
  const sched = task.ScheduleTask as Record<string, unknown> | undefined
  if (sched) {
    hostConf.ScheduleTask = {
      Type: (sched.Type as string) ?? 'daily',
      StartDate: (sched.StartDate as string) ?? '',
      EndDate: (sched.EndDate as string) ?? '',
      StartTime: (sched.StartTime as string) ?? '00:00',
      EndTime: (sched.EndTime as string) ?? '23:59',
      Weekdays: ((sched.Weekdays as number[]) ?? []).slice(),
      MonthDays: ((sched.MonthDays as number[]) ?? []).slice(),
      IntervalValue: (sched.IntervalValue as number) ?? 1,
      IntervalUnit: (sched.IntervalUnit as string) ?? 'days',
    }
  }
  const hs = task.HostScanConf as Record<string, unknown> | undefined
  if (hs) {
    const h = hostConf.HostScanConf
    h.Targets = ((hs.Targets as string[]) ?? []).slice()
    h.ExcludeTargets = ((hs.ExcludeTargets as string[]) ?? []).slice()
    if (h.ExcludeTargets.length) showExclude.value = true
    h.TemplateIde = (hs.TemplateIde as string) ?? ''
    h.PortPreset = (hs.PortPreset as string) ?? 'top100'
    h.Ports = (hs.Ports as string) ?? ''
    h.ExcludePorts = (hs.ExcludePorts as string) ?? ''
    h.ScanMode = (hs.ScanMode as string) ?? 'tcp'
    h.PingBeforeScan = hs.PingBeforeScan !== false
    h.ARPDetect = hs.ARPDetect === true
    h.MaxRetries = (hs.MaxRetries as number) || 2
    h.NodeMaxPPS = (hs.NodeMaxPPS as number) || 8000
    h.TaskMaxPPS = (hs.TaskMaxPPS as number) ?? 0
    h.ProbeTimeout = (hs.ProbeTimeout as number) || 15
    h.UdpProbe = hs.UdpProbe === true
    h.ServiceDetect = hs.ServiceDetect !== false
    h.WebFingerprint = hs.WebFingerprint === true
    h.WeakBrute = hs.WeakBrute === true
    h.WeakServices = ((hs.WeakServices as string[]) ?? []).slice()
    h.WeakUserDict = ((hs.WeakUserDict as string[]) ?? []).slice()
    h.WeakPassDict = ((hs.WeakPassDict as string[]) ?? []).slice()
    h.WeakConcurrency = (hs.WeakConcurrency as number) ?? 20
    h.WeakTimeout = (hs.WeakTimeout as number) ?? 3
    h.PortWorkers = (hs.PortWorkers as number) ?? 500
    h.PortTimeout = (hs.PortTimeout as number) ?? 2
    selectedTemplateId.value = h.TemplateIde
  }
}

// ── TCP 帧处理 ──
// ⚠️ tcpBus 是 fan-out：回调固定 6 参 (commStr1..4, source, data)，data 才是报文原文，
// 必须先 parseData 解码再取 CommandA（曾只声明 1 个参数当消息对象，CommandA 永远是
// undefined，模板列表/保存/删除回执全部匹配不上，2026-10-26 修复）。
function onTcpMessage(_c1: string, _c2: string, _c3: string, _c4: string, _source: string, _data: unknown): void {
  const msg = tcpBus.parseData(_data) as TcpMessage | null
  if (!msg || typeof msg !== 'object') return
  switch (msg.CommandA) {
    case 'HostScanTemplateList': {
      const data = msg.Data as { List?: HostScanTemplate[] } | undefined
      templates.value = Array.isArray(data?.List) ? data.List : []
      // 默认模板解析（2026-10-28）：首装没有偏好时自动落 TOP1000 内置模板；存储 ID 指向
      // 已删模板时同样兜底，避免「模板列表里有模板、却没有任何默认模板」的死状态。
      defaultTplId.value = resolveDefaultHostTplId(templates.value)
      // 新建模式 + 默认模板已标记 + 尚未选择：列表到达后自动应用（首帧 onMounted 时列表未回）
      if (!props.editTaskData && defaultTplId.value && !selectedTemplateId.value) {
        const tpl = templates.value.find(t => String(t.Id) === defaultTplId.value)
        if (tpl) {
          selectedTemplateId.value = String(tpl.Id)
          applyTemplate()
        }
      }
      break
    }
    case 'HostScanTemplateSaveOK':
      $alert.info('OK', t('HostScan.HintTemplateSaved'), 3000)
      loadTemplates()
      break
    case 'HostScanTemplateDelOK':
      // 删的是默认模板时先清掉本地标记；loadTemplates 回包后由 resolveDefaultHostTplId
      // 自动兜底（存储 ID 指向已删模板 → 落 TOP1000 内置模板）。这里不能写"显式取消"
      // 哨兵，否则删完默认模板后开关会永久置灰（2026-10-28）。
      if (defaultTplId.value && defaultTplId.value === selectedTemplateId.value) {
        defaultTplId.value = ''
      }
      selectedTemplateId.value = ''
      templateDraft.Name = ''
      templateDraft.Remark = ''
      tplLangsEn.Name = ''
      tplLangsEn.Remark = ''
      loadTemplates()
      break
    case 'HostScanTemplateErr': {
      const data = msg.Data as { Msg?: string } | undefined
      $alert.error('Error', data?.Msg || t('HostScan.HintTemplateFailed'), 5000)
      break
    }
    case 'NewWebTaskConfig': {
      // GetTaskDetails 回包（新建=草稿分配；编辑=完整配置）。
      // 编辑模式只消费主机类别任务（避免同页 Web 任务回包污染主机面板）；
      // 新建模式必须接受草稿分配的 TaskIde —— 控制器草稿默认是 web 类别，若按类别
      // 过滤，hostConf.TaskIde 永远为空，保存时插入空 ID 任务（占位一条后 UNIQUE
      // 冲突，「保存并开始」从此静默失败）。只取 ID、不覆盖本地主机配置。
      const data = msg.Data as Record<string, unknown> | undefined
      if (!data) break
      const incomingCategory = (data.ScanCategory as string) || 'web'
      if (props.editTaskData) {
        if (incomingCategory !== 'host') break
        hostConf.TaskIde = (data.TaskIde as string) ?? ''
        fillFromEditTask(data)
      } else if ((data.TaskIde as string) && !hostConf.TaskIde) {
        hostConf.TaskIde = (data.TaskIde as string) ?? ''
      }
      break
    }
    case 'GetSetConfig': {
      // 节点清单推送（与 NewWebTask 同源）
      const confData = msg.Data as Record<string, unknown> | undefined
      const uuidConf = confData?.UUIDConf as Record<string, unknown> | undefined
      const guiConf = uuidConf?.GuiConfig as Record<string, unknown> | undefined
      const nodes = guiConf?.ScanNodeArr
      if (Array.isArray(nodes)) scanNodes.value = nodes as ScanNode[]
      break
    }
    case 'SaveTask-suss': {
      saving.value = false
      if (msg.TaskIde && msg.TaskIde !== hostConf.TaskIde) hostConf.TaskIde = msg.TaskIde
      $alert.info('Save Suss', (msg.Data as string) || '', 3000)
      if (props.editTaskData) {
        setTimeout(() => emit('closeEditTask', hostConf.TaskIde), 0)
        return
      }
      // 保存成功 → 重置表单（保留模板选择与节点偏好）
      const keepTemplateId = selectedTemplateId.value
      const keepRandom = randomNode.value
      resetForm()
      selectedTemplateId.value = keepTemplateId
      randomNode.value = keepRandom
      break
    }
    case 'SaveWebTask-err':
      saving.value = false
      $alert.error('Error', (msg.Data as string) || 'Save failed', 5000)
      break
  }
}

function resetForm(): void {
  hostConf.TaskIde = ''
  hostConf.TaskName = ''
  hostConf.TaskRemark = ''
  hostConf.TaskType = 'normal'
  hostConf.TaskStatus = 0
  hostConf.SpecialFlag = 'user'
  hostConf.HostScanConf.Targets = []
  hostConf.HostScanConf.ExcludeTargets = []
}

// ── 生命周期 ──
let unsubscribeTcp: (() => void) | null = null

onMounted(async () => {
  unsubscribeTcp = tcpBus.on('*', onTcpMessage)
  loadTemplates()

  // 首屏预设联动：默认 top100 也会填充预览清单（applyTemplate 回显时同逻辑）
  onPresetChange()

  if (props.editTaskData) {
    // 编辑：用任务列表传来的数据先本地回填（完整配置随后由 NewWebTaskConfig 帧覆盖）
    fillFromEditTask(props.editTaskData)
    window.api?.TcpSend('MainGui', 'GetTaskDetails', '', '',
      JSON.stringify({ CommandA: 'GetTaskDetails', TaskIde: hostConf.TaskIde, Data: {} }))
  } else {
    // 新建：默认模板（模板列表里标记的"默认"）自动选中应用
    if (defaultTplId.value) {
      const tpl = templates.value.find(t => String(t.Id) === defaultTplId.value)
      if (tpl) {
        selectedTemplateId.value = String(tpl.Id)
        applyTemplate()
      }
    }
    window.api?.TcpSend('MainGui', 'GetTaskDetails', '', '',
      JSON.stringify({ CommandA: 'GetTaskDetails', TaskIde: '', Data: {} }))
  }
})

onUnmounted(() => {
  if (unsubscribeTcp) {
    unsubscribeTcp()
    unsubscribeTcp = null
  }
})
</script>

<style scoped>
/* ============================================================
   主机扫描面板样式（2026-10-25 紧凑化改版）：毛玻璃（glassmorphism）设计
   半透明底 + backdrop-filter blur + 细高光描边 + 柔和投影；
   颜色全部走 rgba（浅/深主题下均可读），不依赖主题变量切换。
   紧凑策略：卡片 10px 内边距 / 卡片间距 10px / 控件 5px 9px / 字号整体 -1px；
   布局：全部分组框纵向通栏（2026-10-25 应用户要求废除双栏）+ 底部 sticky 操作栏。
   ============================================================ */

.hs-panel {
  height: 100%;
  overflow-y: auto;
  padding: 10px 12px 6px;
  box-sizing: border-box;
}

/* ── 毛玻璃基类 ── */
.glass {
  background: rgba(127, 137, 158, 0.10);
  backdrop-filter: blur(14px) saturate(1.35);
  -webkit-backdrop-filter: blur(14px) saturate(1.35);
  border: 1px solid rgba(255, 255, 255, 0.22);
  box-shadow: 0 6px 22px rgba(15, 23, 42, 0.10), inset 0 1px 0 rgba(255, 255, 255, 0.18);
  border-radius: 12px;
}

/* ── Tab 分段器 ── */
.hs-tabbar {
  position: sticky;
  top: 0;
  z-index: 20;
  display: inline-flex;
  gap: 4px;
  padding: 3px;
  margin-bottom: 8px;
  border-radius: 999px;
}
.hs-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 14px;
  border: none;
  border-radius: 999px;
  background: transparent;
  color: inherit;
  font-size: 12.5px;
  cursor: pointer;
  transition: all 0.22s ease;
  opacity: 0.75;
}
.hs-tab:hover { opacity: 1; }
.hs-tab.active {
  background: linear-gradient(135deg, rgba(59, 130, 246, 0.85), rgba(14, 165, 233, 0.85));
  color: #fff;
  opacity: 1;
  box-shadow: 0 4px 12px rgba(59, 130, 246, 0.35);
}

.hs-tab-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

/* （hs-two-col/hs-col 已删：2026-10-25 应用户要求 Tab1/Tab2 全部改为纵向通栏——
    分组框独占一行铺满，卡内多输入框由 hs-form-grid auto-fit 在宽屏排一行、窄屏自动换行） */

/* ── 卡片 ── */
.hs-card { padding: 10px 12px; }
.hs-card-head {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-bottom: 8px;
}
.hs-card-icon {
  width: 22px;
  height: 22px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 7px;
  background: linear-gradient(135deg, rgba(59, 130, 246, 0.18), rgba(14, 165, 233, 0.12));
  color: #3b82f6;
  border: 1px solid rgba(59, 130, 246, 0.22);
  flex-shrink: 0;
}
.hs-card-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
}
.hs-card-content { display: flex; flex-direction: column; gap: 8px; }
/* 卡片头右侧总开关（2026-10-30）：弱口令等组的开/关与组标题同行贴右 */
.hs-head-switch { margin-left: auto; }

/* 模板配置顶部语言切换（2026-11-07）：模板管理卡标题行最右，与徽章同行 */
.hs-tpl-lang {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}
.hs-tpl-lang .hs-label { white-space: nowrap; }
.hs-tpl-lang-select { width: 110px; padding: 3px 8px; }
/* 名称/备注标签右侧的当前编辑语言角标：一眼看出输入框写的是哪种语言 */
.hs-tpl-lang-tag {
  margin-left: 5px;
  font-size: 10px;
  line-height: 1;
  padding: 2px 5px;
  border-radius: 8px;
  border: 1px solid rgba(59, 130, 246, 0.35);
  color: #3b82f6;
  font-weight: 600;
  vertical-align: 1px;
}

/* ── 表单 ── */
.hs-form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: 8px 10px;
}
.hs-form-grid.disabled { opacity: 0.55; }
.hs-form-item { display: flex; flex-direction: column; gap: 3px; }
.hs-form-item.disabled { opacity: 0.5; }
/* 横排表单项（2026-10-30）：标签居左、输入框占满右侧（探测参数等数值项） */
.hs-form-item-h {
  display: flex;
  align-items: center;
  gap: 8px;
}
.hs-form-item-h > .hs-label { flex-shrink: 0; white-space: nowrap; }
.hs-form-item-h > .hs-input { flex: 1 1 0; min-width: 56px; width: auto; }
/* 行内标签（2026-10-30）：与段选/开关同排时的表单标签 */
.hs-inline-label {
  font-size: 11px;
  opacity: 0.75;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
}
.hs-label {
  font-size: 11px;
  opacity: 0.75;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.hs-input {
  padding: 5px 9px;
  border-radius: 7px;
  border: 1px solid rgba(127, 137, 158, 0.35);
  background: rgba(255, 255, 255, 0.55);
  color: inherit;
  font-size: 12px;
  outline: none;
  transition: border 0.2s, box-shadow 0.2s;
  box-sizing: border-box;
}
.hs-input:focus {
  border-color: rgba(59, 130, 246, 0.65);
  box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.15);
}
.hs-input:disabled { opacity: 0.55; cursor: not-allowed; }
@media (prefers-color-scheme: dark) {
  .hs-input { background: rgba(15, 23, 42, 0.45); }
}

/* ── 标签化输入 ── */
.hs-tagbox {
  border: 1px solid rgba(127, 137, 158, 0.3);
  border-radius: 10px;
  background: rgba(255, 255, 255, 0.35);
  overflow: hidden;
}
@media (prefers-color-scheme: dark) {
  .hs-tagbox { background: rgba(15, 23, 42, 0.35); }
}
.hs-taglist {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  padding: 6px;
  min-height: 36px;
  align-items: center;
}
.hs-tag {
  display: inline-flex;
  align-items: center;
  gap: 0;
  border-radius: 7px;
  font-size: 11.5px;
  font-family: monospace;
  overflow: hidden;
  border: 1px solid;
  animation: hs-tag-in 0.18s ease;
}
@keyframes hs-tag-in {
  from { transform: scale(0.85); opacity: 0; }
  to { transform: scale(1); opacity: 1; }
}
.hs-tag-type {
  font-style: normal;
  font-family: inherit;
  font-size: 10px;
  font-weight: 600;
  padding: 2px 5px;
  border-right: 1px solid rgba(127, 137, 158, 0.25);
  opacity: 0.85;
}
.hs-tag-text {
  padding: 2px 5px;
  max-width: 280px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hs-tag-x {
  border: none;
  background: transparent;
  color: inherit;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 2px 6px;
  cursor: pointer;
  opacity: 0.55;
}
.hs-tag-x:hover { opacity: 1; }

/* 目标类型配色：IP=蓝 / 网段=紫 / IP段=橙 / 域名=绿 / URL=青 */
.hs-tag-ip {
  background: rgba(59, 130, 246, 0.14);
  border-color: rgba(59, 130, 246, 0.4);
  color: #2563eb;
}
.hs-tag-cidr {
  background: rgba(139, 92, 246, 0.14);
  border-color: rgba(139, 92, 246, 0.4);
  color: #7c3aed;
}
.hs-tag-range {
  background: rgba(234, 88, 12, 0.12);
  border-color: rgba(234, 88, 12, 0.4);
  color: #ea580c;
}
.hs-tag-domain {
  background: rgba(16, 185, 129, 0.14);
  border-color: rgba(16, 185, 129, 0.4);
  color: #059669;
}
.hs-tag-url {
  background: rgba(6, 182, 212, 0.14);
  border-color: rgba(6, 182, 212, 0.4);
  color: #0891b2;
}
.hs-tag-exclude {
  background: rgba(239, 68, 68, 0.12);
  border-color: rgba(239, 68, 68, 0.38);
  color: #dc2626;
}

.hs-tag-input {
  flex: 1;
  min-width: 160px;
  border: none;
  background: transparent;
  color: inherit;
  font-size: 11.5px;
  font-family: monospace;
  padding: 4px 5px;
  outline: none;
}
.hs-tagbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 3px 8px 5px;
  gap: 10px;
}
.hs-tagbar-hint { font-size: 11px; opacity: 0.55; }
.hs-mini-btn {
  border: none;
  background: transparent;
  color: #dc2626;
  font-size: 11px;
  cursor: pointer;
  opacity: 0.8;
}
.hs-mini-btn:hover { opacity: 1; text-decoration: underline; }

/* 排除区（可折叠） */
.hs-exclude { display: flex; flex-direction: column; gap: 8px; }
.hs-exclude-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border: none;
  background: transparent;
  color: inherit;
  font-size: 12px;
  cursor: pointer;
  opacity: 0.8;
  padding: 0;
}
.hs-exclude-toggle:hover { opacity: 1; }
.hs-exclude-toggle svg { transition: transform 0.2s; }

/* ── 档位三卡片 ── */

/* ── 模板卡片网格 ── */
.hs-tpl-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
  gap: 8px;
  /* 模板过多时限高内滚（2026-10-30）：否则网格无限撑高，把整个任务配置页顶出窗口外 */
  max-height: 340px;
  overflow-y: auto;
}
.hs-tpl-card {
  position: relative;
  padding: 9px 11px;
  border-radius: 9px;
  border: 1px solid rgba(127, 137, 158, 0.3);
  background: rgba(255, 255, 255, 0.35);
  cursor: pointer;
  transition: all 0.22s cubic-bezier(0.25, 0.8, 0.25, 1);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
@media (prefers-color-scheme: dark) { .hs-tpl-card { background: rgba(15, 23, 42, 0.35); } }
.hs-tpl-card::before {
  content: '';
  position: absolute;
  left: 0; top: 0; bottom: 0;
  width: 3px;
  background: rgba(59, 130, 246, 0.55);
  transition: background 0.2s;
}
.hs-tpl-card:hover { transform: translateY(-2px); box-shadow: 0 8px 16px rgba(15, 23, 42, 0.16); }
.hs-tpl-card.selected {
  transform: translateY(-4px);
  border-color: rgba(59, 130, 246, 0.85);
  box-shadow: 0 12px 24px rgba(59, 130, 246, 0.30);
  z-index: 5;
}
.hs-tpl-sel-mask {
  position: absolute;
  inset: 0;
  background: linear-gradient(135deg, rgba(59, 130, 246, 0.06), rgba(59, 130, 246, 0.01));
  pointer-events: none;
}
/* 选中角标：圆形对勾徽章（替代原硬编码英文 SELECTED 文本） */
.hs-tpl-check {
  position: absolute;
  right: 8px;
  bottom: 8px;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, #3b82f6, #0ea5e9);
  color: #fff;
  box-shadow: 0 2px 6px rgba(59, 130, 246, 0.4);
}
.hs-tpl-builtin {
  position: absolute;
  top: 7px;
  right: 8px;
  font-size: 10px;
  /* 10px 中文胶囊用常规字重（2026-10-30）：600 在 Windows 下渲染为粗体，小字号糊成一团 */
  font-weight: 500;
  padding: 1px 7px;
  border-radius: 10px;
  background: linear-gradient(135deg, rgba(245, 158, 11, 0.18), rgba(217, 119, 6, 0.14));
  color: #d97706;
  border: 1px solid rgba(245, 158, 11, 0.35);
}
.hs-tpl-head { display: flex; align-items: center; gap: 7px; }
.hs-tpl-icon {
  width: 26px;
  height: 26px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 7px;
  font-size: 12px;
  font-weight: 700;
}
.hs-tpl-icon-top100 { background: rgba(59, 130, 246, 0.14); color: #2563eb; }
.hs-tpl-icon-common { background: rgba(16, 185, 129, 0.14); color: #059669; }
.hs-tpl-icon-all { background: rgba(239, 68, 68, 0.13); color: #dc2626; }
.hs-tpl-icon-custom { background: rgba(139, 92, 246, 0.14); color: #7c3aed; }
.hs-tpl-icon-none { background: rgba(127, 137, 158, 0.14); color: inherit; opacity: 0.7; }
.hs-tpl-name {
  font-size: 12.5px;
  font-weight: 700;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hs-tpl-desc {
  font-size: 10.5px;
  opacity: 0.65;
  line-height: 1.45;
  min-height: 28px;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.hs-tpl-meta { display: flex; flex-wrap: wrap; gap: 4px; }
.hs-tpl-tip { font-size: 10.5px; opacity: 0.5; }

/* ── 徽章胶囊 ── */
.hs-chip {
  display: inline-flex;
  align-items: center;
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 10px;
  /* 模板列表表格视图的「内置」等小胶囊同口径去粗体（2026-10-30） */
  font-weight: 500;
  border: 1px solid;
  white-space: nowrap;
}
.hs-chip-count {
  background: rgba(127, 137, 158, 0.12);
  border-color: rgba(127, 137, 158, 0.3);
  opacity: 0.8;
}
.hs-chip-preset { background: rgba(59, 130, 246, 0.12); border-color: rgba(59, 130, 246, 0.3); color: #2563eb; }
.hs-chip-tcp { background: rgba(16, 185, 129, 0.12); border-color: rgba(16, 185, 129, 0.3); color: #059669; }
.hs-chip-syn { background: rgba(239, 68, 68, 0.12); border-color: rgba(239, 68, 68, 0.3); color: #dc2626; }
.hs-chip-weak { background: rgba(245, 158, 11, 0.12); border-color: rgba(245, 158, 11, 0.32); color: #d97706; }
.hs-chip-fp { background: rgba(6, 182, 212, 0.12); border-color: rgba(6, 182, 212, 0.3); color: #0891b2; }

/* ── 开关 ── */
.hs-switch {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  cursor: pointer;
  user-select: none;
}
.hs-switch input { display: none; }
.hs-switch-track {
  width: 30px;
  height: 17px;
  border-radius: 999px;
  background: rgba(127, 137, 158, 0.35);
  position: relative;
  transition: background 0.22s;
  flex-shrink: 0;
}
.hs-switch-dot {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 13px;
  height: 13px;
  border-radius: 50%;
  background: #fff;
  transition: transform 0.22s;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.25);
}
.hs-switch.on .hs-switch-track {
  background: linear-gradient(135deg, #3b82f6, #0ea5e9);
}
.hs-switch.on .hs-switch-dot { transform: translateX(13px); }
.hs-switch-text {
  font-size: 11.5px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.hs-switch-row { display: flex; flex-wrap: wrap; gap: 6px 16px; }

/* ── 节点行 ── */
.hs-node-row {
  display: flex;
  align-items: flex-end;
  gap: 12px;
  flex-wrap: wrap;
}
.hs-node-select { flex: 1; min-width: 200px; }
.hs-node-select.disabled { opacity: 0.5; }

/* ── 分段按钮（TCP/SYN；2026-10-25 铺满整行：原先 inline 宽度靠左，右侧大片空白） ── */
.hs-seg {
  display: flex;
  width: 100%;
  border: 1px solid rgba(127, 137, 158, 0.35);
  border-radius: 7px;
  overflow: hidden;
}
/* 行内段选（2026-10-30）：与开关同排时不占满整行 */
.hs-seg-row { width: auto; min-width: 176px; }
.hs-seg-btn {
  flex: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  background: transparent;
  color: inherit;
  padding: 6px 12px;
  font-size: 12px;
  cursor: pointer;
  transition: all 0.2s;
  white-space: nowrap;
}
.hs-seg-btn + .hs-seg-btn { border-left: 1px solid rgba(127, 137, 158, 0.3); }
.hs-seg-btn.active {
  background: linear-gradient(135deg, rgba(59, 130, 246, 0.85), rgba(14, 165, 233, 0.85));
  color: #fff;
}

/* ── 弱口令服务选择 ── */
.hs-svc-row { display: flex; flex-wrap: wrap; gap: 6px; }
.hs-svc {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 10px;
  border-radius: 999px;
  border: 1px solid rgba(127, 137, 158, 0.3);
  font-size: 11.5px;
  cursor: pointer;
  transition: all 0.18s;
  background: rgba(255, 255, 255, 0.3);
}
.hs-svc.on {
  border-color: rgba(245, 158, 11, 0.55);
  background: rgba(245, 158, 11, 0.12);
  color: #d97706;
  font-weight: 600;
}
.hs-svc.disabled { opacity: 0.45; cursor: not-allowed; }
.hs-svc input { display: none; }
.hs-weak-note { margin-top: 2px; }

/* ── 按钮 ── */
.hs-actions { display: flex; gap: 8px; flex-wrap: wrap; }
.hs-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 14px;
  border-radius: 8px;
  border: 1px solid transparent;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  color: #fff;
  transition: all 0.2s;
}
.hs-btn:disabled { opacity: 0.5; cursor: not-allowed; }
.hs-btn-save {
  background: linear-gradient(135deg, #10b981, #059669);
  box-shadow: 0 4px 12px rgba(16, 185, 129, 0.3);
}
.hs-btn-start {
  background: linear-gradient(135deg, #3b82f6, #0ea5e9);
  box-shadow: 0 4px 12px rgba(59, 130, 246, 0.3);
}
.hs-btn-sched {
  background: linear-gradient(135deg, #f59e0b, #d97706);
  box-shadow: 0 4px 12px rgba(245, 158, 11, 0.3);
}
.hs-btn-del {
  background: linear-gradient(135deg, #ef4444, #dc2626);
  box-shadow: 0 4px 12px rgba(239, 68, 68, 0.3);
}
.hs-btn-plain {
  background: rgba(127, 137, 158, 0.15);
  color: inherit;
  border-color: rgba(127, 137, 158, 0.35);
}
.hs-btn:not(:disabled):hover { transform: translateY(-1px); filter: brightness(1.06); }

/* ── 描边按钮（2026-10-25，模板操作用）：与新建Web任务 .btn 同规格——
      透明底 + 彩色描边文字、统一 32px 高、圆角 5px、hover 填充。
      原先的 hs-btn 渐变大色块在毛玻璃卡上过重（用户反馈配色与高度都不协调）。 ── */
.hs-btn2 {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 32px;
  padding: 0 14px;
  border-radius: 5px;
  border: 1.5px solid;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.18s ease;
  background: transparent;
  white-space: nowrap;
  box-sizing: border-box;
  flex-shrink: 0;
}
.hs-btn2:disabled { opacity: 0.5; cursor: not-allowed; }
.hs-btn2-success { color: #28a745; border-color: #28a745; }
.hs-btn2-success:hover:not(:disabled) { background: #28a745; color: #fff; }
.hs-btn2-primary { color: #fff; border-color: #4a80f0; background: #4a80f0; }
.hs-btn2-primary:hover:not(:disabled) { background: #3366d6; border-color: #3366d6; }
.hs-btn2-danger { color: #dc3545; border-color: #dc3545; }
.hs-btn2-danger:hover:not(:disabled) { background: #dc3545; color: #fff; }

/* ── 弱口令字典输入区（2026-10-25） ── */
.hs-dict-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 8px 10px;
}
.hs-dict-grid.disabled { opacity: 0.55; }
.hs-textarea {
  resize: vertical;
  min-height: 92px;
  font-family: monospace;
  font-size: 11.5px;
  line-height: 1.5;
  /* pre-wrap（2026-10-30，原 pre）：换行保留且一行放不下自动折行，端口表达式/字典不再横向溢出 */
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.hs-dict-count { font-size: 10.5px; opacity: 0.55; }
.hs-ports-area { min-height: 84px; }
.hs-btn2-secondary { color: #6c757d; border-color: #6c757d; }
.hs-btn2-secondary:hover:not(:disabled) { background: #6c757d; color: #fff; }
.hs-chip-newtpl {
  background: rgba(59, 130, 246, 0.12);
  border-color: rgba(59, 130, 246, 0.35);
  color: #2563eb;
}

/* ── 模板列表 tab（2026-10-25，仿漏洞模版面板风格） ── */
.hs-tpllist-toolbar {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 10px;
}
/* 搜索框加宽（2026-10-27 用户反馈：原 max-width 260px 太短）+ 搜索按钮 */
.hs-tpllist-search { flex: 1 1 320px; min-width: 220px; max-width: 520px; }
.hs-tpllist-search-btn { flex: none; white-space: nowrap; }
.hs-view-switch {
  display: inline-flex;
  border: 1px solid rgba(127, 137, 158, 0.35);
  border-radius: 7px;
  overflow: hidden;
  margin-left: auto;
}
.hs-view-btn {
  border: none;
  background: transparent;
  color: inherit;
  padding: 5px 11px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  opacity: 0.65;
  transition: all 0.2s;
}
.hs-view-btn + .hs-view-btn { border-left: 1px solid rgba(127, 137, 158, 0.3); }
.hs-view-btn:hover { opacity: 1; }
.hs-view-btn.active {
  background: linear-gradient(135deg, rgba(59, 130, 246, 0.85), rgba(14, 165, 233, 0.85));
  color: #fff;
  opacity: 1;
}
.hs-tpllist-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(215px, 1fr));
  gap: 9px;
}
.hs-tpllist-card {
  position: relative;
  padding: 10px 12px;
  border-radius: 9px;
  border: 1px solid rgba(127, 137, 158, 0.3);
  background: rgba(255, 255, 255, 0.35);
  display: flex;
  flex-direction: column;
  gap: 6px;
  overflow: hidden;
  transition: all 0.22s cubic-bezier(0.25, 0.8, 0.25, 1);
}
@media (prefers-color-scheme: dark) { .hs-tpllist-card { background: rgba(15, 23, 42, 0.35); } }
.hs-tpllist-card::before {
  content: '';
  position: absolute;
  left: 0; top: 0; bottom: 0;
  width: 3px;
  background: rgba(59, 130, 246, 0.55);
}
.hs-tpllist-card:hover { transform: translateY(-2px); box-shadow: 0 8px 16px rgba(15, 23, 42, 0.16); }
.hs-tpllist-card.selected {
  border-color: rgba(59, 130, 246, 0.85);
  box-shadow: 0 10px 22px rgba(59, 130, 246, 0.26);
}
.hs-tpllist-head { display: flex; align-items: center; gap: 8px; }
.hs-tpl-default {
  position: absolute;
  top: 7px;
  right: 8px;
  font-size: 10px;
  /* 与 hs-tpl-builtin 同口径：小字号胶囊去粗体（2026-10-30） */
  font-weight: 500;
  padding: 1px 7px;
  border-radius: 10px;
  background: linear-gradient(135deg, rgba(16, 185, 129, 0.18), rgba(5, 150, 105, 0.14));
  color: #059669;
  border: 1px solid rgba(16, 185, 129, 0.4);
}
/* hover 操作遮罩（仿漏洞模版卡 overlay） */
.hs-tpllist-overlay {
  position: absolute;
  inset: 0;
  background: rgba(15, 23, 42, 0.55);
  backdrop-filter: blur(2px);
  display: flex;
  align-items: center;
  justify-content: center;
  opacity: 0;
  transition: opacity 0.2s;
  z-index: 6;
}
.hs-tpllist-card:hover .hs-tpllist-overlay { opacity: 1; }
.hs-overlay-actions { display: flex; gap: 7px; }
.hs-overlay-btn {
  width: 30px;
  height: 30px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.35);
  background: rgba(255, 255, 255, 0.14);
  color: #fff;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: all 0.18s;
}
.hs-overlay-btn:hover { transform: translateY(-1px); filter: brightness(1.15); }
.hs-ov-apply { background: rgba(16, 185, 129, 0.85); border-color: rgba(16, 185, 129, 0.9); }
.hs-ov-edit { background: rgba(59, 130, 246, 0.85); border-color: rgba(59, 130, 246, 0.9); }
.hs-ov-default { background: rgba(245, 158, 11, 0.85); border-color: rgba(245, 158, 11, 0.9); }
.hs-ov-del { background: rgba(239, 68, 68, 0.85); border-color: rgba(239, 68, 68, 0.9); }
.hs-tpllist-empty {
  grid-column: 1 / -1;
  padding: 22px;
  text-align: center;
  font-size: 12px;
  opacity: 0.55;
}
/* 列表视图 */
.hs-tpllist-table-wrap { overflow-x: auto; }
.hs-tpllist-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}
.hs-tpllist-table th {
  text-align: left;
  padding: 6px 8px;
  font-size: 11px;
  font-weight: 600;
  opacity: 0.7;
  border-bottom: 1px solid rgba(127, 137, 158, 0.3);
  white-space: nowrap;
}
.hs-tpllist-table td {
  padding: 6px 8px;
  border-bottom: 1px solid rgba(127, 137, 158, 0.16);
  vertical-align: middle;
}
.hs-tpllist-table tr.selected td { background: rgba(59, 130, 246, 0.08); }
.hs-tpllist-table tr:hover td { background: rgba(127, 137, 158, 0.08); }
.hs-tpllist-cell {
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  display: inline-block;
  vertical-align: middle;
}
.hs-mini-link {
  border: none;
  background: transparent;
  color: #2563eb;
  font-size: 11.5px;
  cursor: pointer;
  padding: 0;
  margin-right: 8px;
}
.hs-mini-link:hover { text-decoration: underline; }
.hs-link-danger { color: #dc2626; }

/* ── 底部常驻操作栏（sticky：滚动到任意位置三个保存类按钮始终可见，
      左右负 margin 出血对齐面板边缘，渐变毛玻璃底保证下方滚过的内容不顶穿） ── */
.hs-actions-bar {
  position: sticky;
  bottom: 0;
  z-index: 30;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin: 2px -12px -6px;
  padding: 10px 12px 12px;
  background: linear-gradient(to top, rgba(127, 137, 158, 0.30) 58%, rgba(127, 137, 158, 0));
  backdrop-filter: blur(10px) saturate(1.3);
  -webkit-backdrop-filter: blur(10px) saturate(1.3);
}

/* ── 定时弹窗 ── */
.modal-overlay {
  position: fixed;
  inset: 0;
  background: rgba(15, 23, 42, 0.45);
  backdrop-filter: blur(3px);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 100;
}
.modal-container {
  width: 560px;
  max-width: 92vw;
  max-height: 86vh;
  overflow-y: auto;
  border-radius: 14px;
  background: rgba(127, 137, 158, 0.16);
  backdrop-filter: blur(18px) saturate(1.4);
  -webkit-backdrop-filter: blur(18px) saturate(1.4);
  border: 1px solid rgba(255, 255, 255, 0.25);
  box-shadow: 0 24px 60px rgba(15, 23, 42, 0.35), inset 0 1px 0 rgba(255, 255, 255, 0.2);
  color: inherit;
}
.modal-header {
  padding: 12px 16px 6px;
}
.modal-title { margin: 0; font-size: 14px; font-weight: 700; }
.modal-body { padding: 8px 16px; display: flex; flex-direction: column; gap: 10px; }
.modal-footer {
  padding: 8px 16px 14px;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
.modern-radio-group { display: flex; gap: 6px; flex-wrap: wrap; }
.radio-card {
  padding: 5px 12px;
  border: 1px solid rgba(127, 137, 158, 0.35);
  border-radius: 8px;
  cursor: pointer;
  font-size: 12.5px;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  background: rgba(255, 255, 255, 0.3);
}
@media (prefers-color-scheme: dark) { .radio-card { background: rgba(15, 23, 42, 0.3); } }
.radio-card.active {
  border-color: rgba(59, 130, 246, 0.75);
  background: rgba(59, 130, 246, 0.12);
}
.radio-card input { display: none; }
.hs-sched-row { display: flex; gap: 8px; align-items: center; }
.hs-sched-row .hs-input { flex: 1; }
.weekday-picker { display: flex; gap: 6px; flex-wrap: wrap; }
.weekday-dot {
  padding: 3px 9px;
  border: 1px solid rgba(127, 137, 158, 0.35);
  border-radius: 14px;
  cursor: pointer;
  font-size: 11.5px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.weekday-dot.active {
  border-color: rgba(59, 130, 246, 0.75);
  color: #2563eb;
  background: rgba(59, 130, 246, 0.1);
}
.weekday-dot input { display: none; }
.month-grid {
  display: grid;
  grid-template-columns: repeat(8, 30px);
  gap: 4px;
}
.month-day {
  width: 30px;
  height: 26px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px solid rgba(127, 137, 158, 0.3);
  border-radius: 6px;
  cursor: pointer;
  font-size: 11.5px;
}
.month-day.active {
  background: linear-gradient(135deg, #3b82f6, #0ea5e9);
  color: #fff;
  border-color: transparent;
}
.month-day input { display: none; }
</style>
