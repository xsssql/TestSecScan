<!--文件名:TaskDetailView.vue-->
<!--
  任务详情查看器（2026-12-16 新增 / 同日重做视觉与关闭交互 / 2026-12-26 修复一批显示缺陷）

  入口：任务列表 → 鼠标右键 → 「查看详情」（8000+ 动态页签，可同时打开多个任务）。

  展示来源（全部真实数据）：
    · 任务列表行（props.task）提供库中实时统计列（状态/进度/并发/HTTP请求数/漏洞等级计数等）；
    · 控制器 GetTaskDetails（ApiGetNewWebTaskConfig）提供完整任务配置（与「编辑任务」同源）；
    · 控制器 FingerProfileLookup 提供该任务各域名已识别的站点指纹画像（语言/应用/服务器等）。
  合并规则：配置字段覆盖任务行同名字段，但「实时统计列」始终优先取任务列表行（避免配置快照
  里的旧值/零值把实时计数盖掉，例如 Http请求数 4 被配置快照的 2 覆盖、扫描模板数被 0 覆盖）。
  只读展示，不修改任务、不触发扫描。

  2026-12-26 修复（用户报障）：
    1. 面板打开后从不更新 → 实时统计列改为订阅控制器推送的 OneTaskListData / TaskListData 增量，
       并在任务处于扫描/排队/暂停/挂起或 AI 执行中时每 4 秒重拉一次配置与指纹画像；
    2. 大量字段名直接显示英文（ProxyMode、SiteLang、表头 NodeUUID 等）→ 全部走语言包；
    3. 文字超出卡片、纵向无法滚动、底部卡片显示不全 → 标签/值允许换行、网格列 minmax(0,1fr)、
       滚动区显式 min-height:0，KPI 卡片自适应换行；
    4. 缺少站点指纹 / 网站语言 / 指纹过滤情况 → 新增「网站指纹识别」卡片与「指纹过滤跳过」明细；
    5. 「漏洞模板 / 扫描进度 / AI 设置」为空时只有「无数据」→ 任务结束时控制器会清空
       ScanningProgress 与 AllScanPoc，现给出明确说明而不是留白。
-->
<template>
  <div class="tdv-root">
    <!-- 顶部英雄栏：返回 / 标题 / 状态 / 刷新 / 关闭 -->
    <div class="tdv-hero">
      <div class="tdv-hero-left">
        <button class="tdv-back-btn" :title="$t('TaskDetailView.Action.Back')" @click="handleClose">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><line x1="19" y1="12" x2="5" y2="12"/><polyline points="12 19 5 12 12 5"/></svg>
          <span>{{ $t('TaskDetailView.Action.Back') }}</span>
        </button>
        <div class="tdv-hero-title">
          <div class="tdv-title-row">
            <span class="tdv-kicker">{{ $t('TaskDetailView.Title') }}</span>
            <h2 class="tdv-task-name" :title="taskName">{{ taskName || '—' }}</h2>
            <span class="tdv-status" :class="'st-' + Number(cfg.TaskStatus)">{{ taskStatusText }}</span>
            <span class="tdv-priority" :class="'pr-' + priorityKey">{{ priorityText }}</span>
          </div>
          <div class="tdv-sub-row">
            <button class="tdv-ide-chip" :title="taskIde" @click="copyIde">
              <span class="tdv-ide-key">{{ $t('TaskDetailView.F.TaskIde') }}</span>
              <code>{{ taskIde }}</code>
              <span v-if="copiedIde" class="tdv-copied">{{ $t('TaskDetailView.Copied') }}</span>
            </button>
            <span class="tdv-meta-pill">{{ $t('TaskList.Page.Col.ScanCategory') }}: {{ scanCategoryText }}</span>
            <span class="tdv-meta-pill">{{ $t('TaskList.Page.Col.TaskType') }}: {{ taskTypeText }}</span>
            <span v-if="loading" class="tdv-loading-pill">{{ $t('TaskDetailView.Loading') }}</span>
            <span v-else-if="polling" class="tdv-live-pill">{{ $t('TaskDetailView.AutoRefresh') }}</span>
          </div>
        </div>
      </div>
      <div class="tdv-hero-actions">
        <button class="tdv-btn tdv-btn-ghost" :disabled="loading" @click="reload">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
          {{ loading ? $t('common.loadingDots') : $t('common.refresh') }}
        </button>
        <button class="tdv-btn tdv-btn-close" :title="$t('TaskDetailView.Action.Close')" @click="handleClose">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          {{ $t('TaskDetailView.Action.Close') }}
        </button>
      </div>
    </div>

    <div class="tdv-body">
      <div class="tdv-updated" v-if="lastUpdated">{{ $t('TaskDetailView.UpdatedAt') }}: {{ lastUpdated }}</div>

      <!-- 概览 KPI -->
      <div class="tdv-kpis">
        <div class="tdv-kpi tdv-kpi-vuln">
          <div class="tdv-kpi-top">
            <span class="tdv-kpi-label">{{ $t('TaskList.Page.Col.VulnTotal') }}</span>
            <span class="tdv-kpi-icon icon-vuln">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3Z"/><path d="M12 9v4"/><path d="M12 17h.01"/></svg>
            </span>
          </div>
          <div class="tdv-kpi-value">{{ vulnTotal }}</div>
          <div class="tdv-kpi-chips">
            <span class="chip c-critical">{{ $t('common.levelCritical') }} {{ vulnStats.critical }}</span>
            <span class="chip c-high">{{ $t('common.levelHighFull') }} {{ vulnStats.high }}</span>
            <span class="chip c-medium">{{ $t('common.levelMediumFull') }} {{ vulnStats.medium }}</span>
            <span class="chip c-low">{{ $t('common.levelLowFull') }} {{ vulnStats.low }}</span>
            <span v-if="vulnStats.info > 0" class="chip c-info">{{ $t('common.levelInfo') }} {{ vulnStats.info }}</span>
            <span class="chip c-fixed">{{ $t('common.statusFixed') }} {{ vulnStats.fixed }}</span>
            <span class="chip c-muted">{{ $t('common.statusFalsePositive') }} {{ vulnStats.false }}</span>
            <span class="chip c-muted">{{ $t('common.statusIgnored') }} {{ vulnStats.ignore }}</span>
          </div>
        </div>

        <div class="tdv-kpi">
          <div class="tdv-kpi-top">
            <span class="tdv-kpi-label">{{ $t('TaskList.Page.Col.HttpReqPackNum') }}</span>
            <span class="tdv-kpi-icon icon-req">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>
            </span>
          </div>
          <div class="tdv-kpi-value">{{ httpReqCount }}</div>
          <div class="tdv-kpi-sub">{{ $t('TaskDetailView.Basic.CurrentConcurrency') }}: <b>{{ cfg.CurrentConcurrency ?? '—' }}</b> · {{ $t('TaskList.Page.Col.ScanProgress') }}: <b>{{ cfg.ScanProgress || '—' }}</b></div>
        </div>

        <div class="tdv-kpi">
          <div class="tdv-kpi-top">
            <span class="tdv-kpi-label">{{ $t('TaskList.Page.Col.SelectedVulNum') }}</span>
            <span class="tdv-kpi-icon icon-tpl">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 2 2 7l10 5 10-5-10-5z"/><path d="m2 17 10 5 10-5"/><path d="m2 12 10 5 10-5"/></svg>
            </span>
          </div>
          <div class="tdv-kpi-value">{{ selectedVulCount }}<span v-if="selectedVulDerived" class="tdv-derived-tag">{{ $t('TaskDetailView.Basic.DerivedHistory') }}</span></div>
          <div class="tdv-kpi-sub">{{ $t('TaskDetailView.Basic.TemplateIde') }}: <b class="mono selectable">{{ templateName }}</b></div>
        </div>

        <div class="tdv-kpi">
          <div class="tdv-kpi-top">
            <span class="tdv-kpi-label">{{ $t('ScanTask.Field.Duration') }}</span>
            <span class="tdv-kpi-icon icon-time">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>
            </span>
          </div>
          <div class="tdv-kpi-value tdv-kpi-value-time">{{ durationText }}</div>
          <div class="tdv-kpi-sub">{{ fmtTime(cfg.ScanStartTime) }} → {{ fmtTime(cfg.ScanStartEndTime) }}</div>
        </div>
      </div>

      <!-- ① 基本信息 -->
      <div class="tdv-card">
        <div class="tdv-card-head">
          <span class="tdv-card-icon">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>
          </span>
          <span class="tdv-card-title">{{ $t('CaResult.Detail.BasicInfo') }}</span>
          <span class="tdv-card-count">{{ $t('TaskList.Page.Col.TaskStatus') }} · {{ taskStatusText }}</span>
        </div>
        <div class="tdv-grid">
          <div class="tdv-item"><span class="k">{{ $t('TaskList.Page.Col.TaskName') }}</span><span class="v selectable" :title="cfg.TaskName">{{ cfg.TaskName || '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskList.Page.Col.TaskType') }}</span><span class="v">{{ taskTypeText }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.ScanCategory') }}</span><span class="v">{{ scanCategoryText }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('ScanTask.Field.Priority') }}</span><span class="v"><span class="tdv-priority-inline" :class="'pr-' + priorityKey">{{ priorityText }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskList.Page.Col.ScanProgress') }}</span>
            <span class="v"><span class="tdv-progress-inline"><span class="tdv-progress-bar" :style="{ width: progressPercent + '%' }"></span></span><span class="tdv-progress-text">{{ cfg.ScanProgress || '—' }}</span></span>
          </div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.SelectedEngine') }}</span><span class="v mono selectable">{{ engineLabel || '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('common.createTime') }}</span><span class="v">{{ fmtTime(cfg.CreateTime) }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskList.Page.Col.ScanStartTime') }}</span><span class="v">{{ fmtTime(cfg.ScanStartTime) }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskList.Page.Col.ScanStartEndTime') }}</span><span class="v">{{ fmtTime(cfg.ScanStartEndTime) }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('ScanTask.Field.Duration') }}</span><span class="v">{{ durationText }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskList.Page.Col.AiStatus') }}</span><span class="v">{{ aiStatusText }}<template v-if="cfg.AiProgress"> · {{ cfg.AiProgress }}%</template></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.Basic.CurrentConcurrency') }}</span><span class="v">{{ cfg.CurrentConcurrency ?? '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskList.Page.Col.HttpReqPackNum') }}</span><span class="v">{{ httpReqCount }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.Basic.ScanBatch') }}</span><span class="v mono selectable">{{ cfg.ScanBatch || '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.Basic.SelectedUrls') }}</span><span class="v">{{ urlRowCount }}</span></div>
          <div class="tdv-item tdv-item-full"><span class="k">{{ $t('TaskList.Page.Col.TaskRemark') }}</span><span class="v selectable">{{ cfg.TaskRemark || '—' }}</span></div>
          <div class="tdv-item tdv-item-full" v-if="cfg.SpecialFlag"><span class="k">{{ $t('TaskDetailView.Basic.SpecialFlag') }}</span><span class="v">{{ specialFlagText }}</span></div>
          <div class="tdv-item tdv-item-full" v-if="cfg.PauseReason"><span class="k">{{ $t('TaskDetailView.Basic.PauseReason') }}</span><span class="v">{{ pauseReasonText }}</span></div>
          <div class="tdv-item tdv-item-full" v-if="cfg.ScanError"><span class="k">{{ $t('TaskDetailView.Basic.ScanError') }}</span><span class="v selectable error-text">{{ cfg.ScanError }}</span></div>
          <div class="tdv-item tdv-item-full">
            <span class="k">{{ $t('TaskList.Page.Col.ScanDomain') }}</span>
            <div class="v" v-if="scanDomains.length">
              <span class="tdv-tag-list">
                <span v-for="d in scanDomains" :key="d" class="tdv-domain-chip selectable">{{ d }}</span>
              </span>
            </div>
            <span v-else class="v">—</span>
          </div>
          <div class="tdv-item tdv-item-full" v-if="cfg.ScanningRange"><span class="k">{{ $t('TaskDetailView.F.ScanningRange') }}</span><span class="v selectable">{{ cfg.ScanningRange }}</span></div>
          <div class="tdv-item tdv-item-full" v-if="cfg.SkipScanDomainIP"><span class="k">{{ $t('TaskDetailView.F.SkipScanDomainIP') }}</span><span class="v selectable">{{ cfg.SkipScanDomainIP }}</span></div>
        </div>
      </div>

      <!-- ② 站点指纹识别（控制器缓存的各域名技术画像）+ 网站语言 + 指纹过滤情况 -->
      <div class="tdv-card">
        <div class="tdv-card-head">
          <span class="tdv-card-icon">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 11c0-3 2-5 5-5s5 2 5 5c0 3-2 5-5 5-1.5 0-2.5-.5-3-1"/><path d="M12 11c0-3-2-5-5-5s-5 2-5 5c0 3 2 5 5 5 1.5 0 2.5-.5 3-1"/><line x1="8" y1="16" x2="16" y2="22"/><line x1="16" y1="16" x2="8" y2="22"/></svg>
          </span>
          <span class="tdv-card-title">{{ $t('TaskDetailView.Fp.Title') }}</span>
          <span class="tdv-card-count">{{ $t('TaskDetailView.Fp.IdentifiedCount', { a: identifiedCount, b: scanDomains.length }) }}</span>
        </div>
        <div class="tdv-fp-config">
          <div class="tdv-item"><span class="k">{{ $t('common.fingerprintFilter') }}</span><span class="v">{{ fingerprintFilterModeText }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.FingerprintActiveProbe') }}</span><span class="v"><span class="tdv-bool" :class="activeProbeOn ? 'on' : 'off'">{{ yesNo(activeProbeOn) }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.SiteLang') }}</span><span class="v">{{ siteLangText(cfg.SiteLang) }}</span></div>
        </div>
        <div class="tdv-fp-list">
          <div v-if="!scanDomains.length" class="tdv-empty">{{ $t('TaskDetailView.Fp.NoDomain') }}</div>
          <div v-for="d in scanDomains" :key="d" class="tdv-fp-row">
            <div class="tdv-fp-domain">
              <span class="tdv-fp-name selectable">{{ d }}</span>
              <span v-if="profileOf(d).HasData" class="tdv-fp-lang">{{ $t('TaskDetailView.Fp.DetectedLang') }}: <b>{{ profileLangOf(d) || $t('common.siteLangUnknown') }}</b></span>
              <span class="tdv-fp-state" :class="profileOf(d).HasData ? 'ok' : ''">{{ profileOf(d).HasData ? $t('TaskDetailView.Fp.Identified') : $t('TaskDetailView.Fp.NoProfile') }}</span>
            </div>
            <FingerChainView v-if="profileOf(d).HasData" compact
              :main="profileChainOf(d).main" :badges="profileChainOf(d).badges"/>
            <div v-if="profileOf(d).HasData" class="tdv-fp-meta">
              <span v-if="profileOf(d).Coverage">{{ $t('common.fingerprintCoverage') }}: {{ profileOf(d).Coverage }}</span>
              <span v-if="profileOf(d).UpdatedAt">{{ $t('TaskDetailView.Fp.UpdatedAt') }}: {{ fmtUnix(profileOf(d).UpdatedAt) }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- ③ 扫描参数 -->
      <div class="tdv-card">
        <div class="tdv-card-head">
          <span class="tdv-card-icon">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg>
          </span>
          <span class="tdv-card-title">{{ $t('common.scanConfig') }}</span>
        </div>
        <div class="tdv-grid tdv-grid-3">
          <div class="tdv-item"><span class="k">{{ $t('common.maxConcurrencyCount') }}</span><span class="v">{{ cfg.ScanConcurrency ?? '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('common.retryCount') }}</span><span class="v">{{ cfg.RetryCount ?? '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('common.timeoutSeconds') }}</span><span class="v">{{ cfg.Timeout ?? '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('ScanTask.Field.PageEncoding') }}</span><span class="v">{{ cfg.PageEncoding || '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('ScanTask.Field.CookieRefresh') }}</span><span class="v"><span class="tdv-bool" :class="cfg.RefreshCookie ? 'on' : 'off'">{{ yesNo(cfg.RefreshCookie) }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.ProxyMode') }}</span><span class="v">{{ cfg.ProxyMode || '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.AutoCrawl') }}</span><span class="v"><span class="tdv-bool" :class="cfg.EnableAutoCrawl ? 'on' : 'off'">{{ yesNo(cfg.EnableAutoCrawl) }}</span> · {{ $t('TaskDetailView.F.AutoCrawlDepth') }} {{ cfg.AutoCrawlDepth ?? '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.AutoCrawlVisited') }}</span><span class="v">{{ cfg.AutoCrawlVisited ?? 0 }} / {{ cfg.AutoCrawlAccepted ?? 0 }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.SmartThreadAdjust') }}</span><span class="v">{{ triState(cfg.SmartThreadAdjust) }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.EnablePocScan') }}</span><span class="v">{{ triState(cfg.EnablePocScan) }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.EnableCveLibMatch') }}</span><span class="v">{{ triState(cfg.EnableCveLibMatch) }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.RealtimeSensitiveMatch') }}</span><span class="v"><span class="tdv-bool" :class="cfg.RealtimeSensitiveMatch ? 'on' : 'off'">{{ yesNo(cfg.RealtimeSensitiveMatch) }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.ISMultiNodeScan') }}</span><span class="v"><span class="tdv-bool" :class="cfg.ISMultiNodeScan ? 'on' : 'off'">{{ yesNo(cfg.ISMultiNodeScan) }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.IsIncrementalScan') }}</span><span class="v"><span class="tdv-bool" :class="incremental ? 'on' : 'off'">{{ yesNo(incremental) }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.RandomAssignScanNode') }}</span><span class="v"><span class="tdv-bool" :class="cfg.RandomAssignScanNode ? 'on' : 'off'">{{ yesNo(cfg.RandomAssignScanNode) }}</span></span></div>
          <div class="tdv-item tdv-item-full"><span class="k">{{ $t('TaskDetailView.F.SecTestProxyAddress') }}</span><span class="v selectable">{{ cfg.SecTestProxyAddress || '—' }}</span></div>
          <div class="tdv-item tdv-item-full"><span class="k">{{ $t('TaskDetailView.F.CaptureDownProxyAddress') }}</span><span class="v selectable">{{ cfg.CaptureDownProxyAddress || '—' }}</span></div>
          <div class="tdv-item tdv-item-full"><span class="k">{{ $t('TaskDetailView.F.GlobalCookies') }}</span><span class="v selectable">{{ cfg.GlobalCookies || '—' }}</span></div>
          <div class="tdv-item tdv-item-full"><span class="k">{{ $t('TaskDetailView.F.DefaultCustomProtocolHeader') }}</span><span class="v selectable">{{ protocolHeaderText }}</span></div>
        </div>
      </div>

      <!-- ④ 引擎信息 -->
      <div class="tdv-card">
        <div class="tdv-card-head">
          <span class="tdv-card-icon">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="2" width="20" height="8" rx="2"/><rect x="2" y="14" width="20" height="8" rx="2"/><line x1="6" y1="6" x2="6.01" y2="6"/><line x1="6" y1="18" x2="6.01" y2="18"/></svg>
          </span>
          <span class="tdv-card-title">{{ $t('ScanTask.Section.Engine') }}</span>
          <span class="tdv-card-count">{{ (cfg.ScanNodeArr || []).length }} {{ $t('TaskDetailView.Nodes') }}</span>
        </div>
        <div class="tdv-grid tdv-grid-3">
          <div class="tdv-item"><span class="k">{{ $t('ScanTask.Field.EngineName') }}</span><span class="v">{{ engineName || '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('ScanTask.Field.EngineUuid') }}</span><span class="v mono selectable">{{ cfg.SelectedEngine || '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('ScanTask.Field.EngineIp') }}</span><span class="v mono selectable">{{ engineIP || '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.ScanNodeMitmProxyPort') }}</span><span class="v">{{ cfg.ScanNodeMitmProxyPort || '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.ControllerProxyListenPort') }}</span><span class="v">{{ cfg.ControllerProxyListenPort || '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.TunnelPort') }}</span><span class="v">{{ cfg.TunnelPortMin ?? '—' }} ~ {{ cfg.TunnelPortMax ?? '—' }}</span></div>
          <div class="tdv-item tdv-item-full">
            <span class="k">{{ $t('TaskDetailView.F.ScanNodeArr') }}</span>
            <div class="v">
              <span v-if="scanNodeArr.length" class="tdv-tag-list">
                <span v-for="(n, i) in scanNodeArr" :key="n.NodeUUID || i" class="tdv-node-chip">
                  <span class="tdv-node-dot" :class="{ online: n.NodeStatus === 'online' }"></span>
                  {{ n.NodeName || n.NodeUUID || '?' }}
                  <span class="tdv-node-ip">{{ n.NodeIP || '?' }}</span>
                </span>
              </span>
              <span v-else class="tdv-muted">{{ $t('TaskDetailView.NodesOfflineHint') }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- ⑤ 漏洞模板 / 扫描范围 -->
      <div class="tdv-card">
        <div class="tdv-card-head">
          <span class="tdv-card-icon">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 2 2 7l10 5 10-5-10-5z"/><path d="m2 17 10 5 10-5"/><path d="m2 12 10 5 10-5"/></svg>
          </span>
          <span class="tdv-card-title">{{ $t('TaskDetailView.VulnTemplate') }}</span>
          <span class="tdv-card-count">{{ $t('TaskList.Page.Col.SelectedVulNum') }} {{ selectedVulCount }}</span>
        </div>
        <div class="tdv-grid tdv-grid-3">
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.Basic.TemplateIde') }}</span><span class="v"><span>{{ templateName }}</span><span class="tdv-id-note mono selectable">{{ cfg.VulnTemplateCalc?.TemplateIde || '—' }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.SelectedVulnIds') }}</span><span class="v">{{ idCountText(cfg.SelectedVulnIds) }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.AllScanPoc') }}</span><span class="v">{{ idCountText(cfg.AllScanPoc) }}<span v-if="taskFinished && !cfg.AllScanPoc?.length" class="tdv-id-note">{{ $t('TaskDetailView.State.PocReleased') }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.SelectedVulnIdsAdd') }}</span><span class="v">{{ idCountText(cfg.SelectedVulnIdsAdd) }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.SelectedVulnIdsSub') }}</span><span class="v">{{ idCountText(cfg.SelectedVulnIdsSub) }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.F.SearchKey') }}</span><span class="v selectable">{{ cfg.VulnTemplateCalc?.SearchKey || '—' }}</span></div>
          <div class="tdv-item tdv-item-full" v-if="cfg.SelectedVulnIds?.length">
            <span class="k">{{ $t('TaskDetailView.F.SelectedVulnIds') }}</span>
            <div class="v"><span class="tdv-tag-list"><span v-for="id in cfg.SelectedVulnIds" :key="id" class="tdv-id-chip mono selectable">{{ id }}</span></span></div>
          </div>
          <div class="tdv-item tdv-item-full" v-if="cfg.SelectedVulnIdsAdd?.length">
            <span class="k">{{ $t('TaskDetailView.F.SelectedVulnIdsAdd') }}</span>
            <div class="v"><span class="tdv-tag-list"><span v-for="id in cfg.SelectedVulnIdsAdd" :key="id" class="tdv-id-chip mono selectable">{{ id }}</span></span></div>
          </div>
          <div class="tdv-item tdv-item-full" v-if="cfg.SelectedVulnIdsSub?.length">
            <span class="k">{{ $t('TaskDetailView.F.SelectedVulnIdsSub') }}</span>
            <div class="v"><span class="tdv-tag-list"><span v-for="id in cfg.SelectedVulnIdsSub" :key="id" class="tdv-id-chip mono selectable">{{ id }}</span></span></div>
          </div>
          <div class="tdv-item tdv-item-full" v-if="cfg.AllScanPoc?.length">
            <span class="k">{{ $t('TaskDetailView.F.AllScanPoc') }}</span>
            <div class="v"><span class="tdv-tag-list"><span v-for="id in cfg.AllScanPoc" :key="id" class="tdv-id-chip mono selectable">{{ id }}</span></span></div>
          </div>
          <div class="tdv-item tdv-item-full">
            <span class="k">{{ $t('TaskDetailView.F.SelectionHistory') }}</span>
            <div class="v">
              <span v-if="selectionHistoryText" class="selectable">{{ selectionHistoryText }}</span>
              <span v-else class="tdv-muted">{{ $t('TaskDetailView.State.NoSelection') }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- ⑥ 扫描进度（节点明细，含指纹过滤跳过情况） -->
      <div class="tdv-card">
        <div class="tdv-card-head">
          <span class="tdv-card-icon">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/></svg>
          </span>
          <span class="tdv-card-title">{{ $t('TaskDetailView.ScanningProgress') }}</span>
          <span class="tdv-card-count">{{ progressRows.length }}</span>
        </div>
        <div v-if="progressRows.length" class="tdv-table-wrap">
          <table class="tdv-table">
            <thead>
            <tr>
              <th>{{ $t('TaskDetailView.Col.Node') }}</th>
              <th>{{ $t('TaskDetailView.Col.AssignPoc') }}</th>
              <th>{{ $t('TaskDetailView.Col.CompletePoc') }}</th>
              <th>{{ $t('TaskList.Page.Col.HttpReqPackNum') }}</th>
              <th>{{ $t('TaskDetailView.Basic.CurrentConcurrency') }}</th>
              <th>{{ $t('TaskDetailView.Col.SkippedPoc') }}</th>
              <th>{{ $t('TaskDetailView.Col.AssignHash') }}</th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="(p, i) in progressRows" :key="p.node + '-' + i">
              <td class="nowrap"><span class="tdv-node-name">{{ nodeName(p.node) }}</span><span class="tdv-id-note mono selectable">{{ p.node }}</span></td>
              <td>
                <button class="tdv-link" @click="toggle('assign-' + i)">{{ $t('TaskDetailView.Unit.Count', { n: listLen(p.AssignPoc) }) }}</button>
                <div v-if="expanded['assign-' + i]" class="tdv-tag-list tdv-cell-list"><span v-for="id in toList(p.AssignPoc)" :key="id" class="tdv-id-chip mono selectable">{{ id }}</span></div>
              </td>
              <td>
                <button class="tdv-link" @click="toggle('done-' + i)">{{ $t('TaskDetailView.Unit.Count', { n: listLen(p.ScanCompletePoC) }) }}</button>
                <div v-if="expanded['done-' + i]" class="tdv-tag-list tdv-cell-list"><span v-for="id in toList(p.ScanCompletePoC)" :key="id" class="tdv-id-chip mono selectable">{{ id }}</span></div>
              </td>
              <td>{{ p.HttpReqPackNum ?? '—' }}</td>
              <td>{{ p.CurrentConcurrency ?? '—' }}</td>
              <td>
                <template v-if="toList(p.SkippedPoc).length">
                  <button class="tdv-link tdv-link-warn" @click="toggle('skip-' + i)">{{ $t('TaskDetailView.Unit.Count', { n: toList(p.SkippedPoc).length }) }}</button>
                  <div v-if="expanded['skip-' + i]" class="tdv-tag-list tdv-cell-list"><span v-for="id in toList(p.SkippedPoc)" :key="id" class="tdv-id-chip tdv-id-chip-warn mono selectable">{{ id }}</span></div>
                </template>
                <span v-else class="tdv-muted">0</span>
              </td>
              <td>
                <button class="tdv-link" @click="toggle('hash-' + i)">{{ $t('TaskDetailView.Unit.Count', { n: listLen(p.AssignHash) }) }}</button>
                <div v-if="expanded['hash-' + i]" class="tdv-tag-list tdv-cell-list"><span v-for="h in toList(p.AssignHash)" :key="h" class="tdv-id-chip mono selectable">{{ h }}</span></div>
              </td>
            </tr>
            </tbody>
          </table>
          <div v-if="!skippedTotal" class="tdv-empty-note">{{ $t('TaskDetailView.Fp.SkippedNone') }}</div>
        </div>
        <div v-else class="tdv-empty">{{ taskFinished ? $t('TaskDetailView.State.ProgressCleared') : $t('common.noData') }}</div>
      </div>

      <!-- ⑦ AI 设置 -->
      <div class="tdv-card">
        <div class="tdv-card-head">
          <span class="tdv-card-icon">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 2a4 4 0 0 0-4 4v1a4 4 0 0 0 0 8v1a4 4 0 0 0 8 0v-1a4 4 0 0 0 0-8V6a4 4 0 0 0-4-4z"/><line x1="12" y1="2" x2="12" y2="22"/></svg>
          </span>
          <span class="tdv-card-title">AI {{ $t('TaskDetailView.Settings') }}</span>
          <span class="tdv-card-count"><span class="tdv-bool" :class="aiEnabled ? 'on' : 'off'">{{ aiEnabled ? $t('common.enabledState') : $t('common.disabledState') }}</span></span>
        </div>
        <div class="tdv-grid tdv-grid-3">
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.Ai.Enabled') }}</span><span class="v"><span class="tdv-bool" :class="aiEnabled ? 'on' : 'off'">{{ yesNo(aiEnabled) }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.Ai.Threads') }}</span><span class="v">{{ cfg.AiSettings?.Threads ?? '—' }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.Ai.PreferBrowserControl') }}</span><span class="v"><span class="tdv-bool" :class="cfg.AiSettings?.PreferBrowserControl ? 'on' : 'off'">{{ yesNo(cfg.AiSettings?.PreferBrowserControl) }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.Ai.ScaEnabled') }}</span><span class="v">{{ triState(cfg.AiSettings?.ScaEnabled, false) }}</span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.Ai.AuditEnabled') }}</span><span class="v"><span class="tdv-bool" :class="cfg.AiSettings?.AuditSettings?.Enabled ? 'on' : 'off'">{{ yesNo(cfg.AiSettings?.AuditSettings?.Enabled) }}</span></span></div>
          <div class="tdv-item"><span class="k">{{ $t('TaskDetailView.Ai.AuditRules') }}</span><span class="v">{{ ruleCountText }}</span></div>
          <div class="tdv-item" v-if="cfg.AiSettings?.Executor"><span class="k">{{ $t('TaskDetailView.Ai.Executor') }}</span><span class="v">{{ cfg.AiSettings.Executor }}</span></div>
          <div class="tdv-item tdv-item-full">
            <span class="k">{{ $t('TaskDetailView.Ai.AuditFiles') }}</span>
            <div class="v">
              <span v-if="(cfg.AiSettings?.AuditFiles || []).length" class="tdv-tag-list"><span v-for="f in cfg.AiSettings.AuditFiles" :key="f.Hash || f.Name" class="tdv-id-chip selectable">{{ f.Name }}<span v-if="f.SizeMB"> · {{ f.SizeMB }} MB</span></span></span>
              <span v-else class="tdv-muted">0</span>
            </div>
          </div>
        </div>
      </div>

      <!-- ⑧ 原始配置（可折叠） -->
      <div class="tdv-card tdv-raw-card">
        <div class="tdv-card-head tdv-clickable" @click="showRaw = !showRaw">
          <span class="tdv-card-icon">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>
          </span>
          <span class="tdv-card-title">{{ showRaw ? '▾' : '▸' }} {{ $t('TaskDetailView.RawJson') }}</span>
          <span class="tdv-card-count">{{ rawSizeText }}</span>
        </div>
        <pre v-if="showRaw" class="tdv-raw">{{ prettyRaw }}</pre>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import tcpBus from '@/components/js/utils/tcpBus'
import { safeParseMessage } from '@/components/js/tools'
import FingerChainView from '@/components/Fingerprint/FingerChainView.vue'

/**
 * TaskDetailView —— 任务详情查看器（2026-12-16，重做版；2026-12-26 修复显示与实时刷新）。
 *
 * 数据源与「扫描结果 → 任务详情」页签（ScanResult / TaskDetailPanel）同源：
 *   - 控制器 `GetTaskDetails` → `NewWebTaskConfig` 回包（`ApiGetNewWebTaskConfig`
 *     读 webScanTask.JsonText 的完整任务配置）；
 *   - 任务列表行 props.task 提供库中实时统计列（任务列表查询直接读列，比配置快照新）；
 *   - 控制器 `FingerProfileLookup` → 各域名站点指纹画像（缓存键为 flow.Domain）。
 * 只读展示，不修改任务、不触发扫描。
 */
const props = defineProps<{
  /** 任务列表行对象（含 TaskIde/TaskName/TaskStatus/ScanDomain/HttpReqPackNum 等） */
  task: any
  /** 该页签是否为当前选中页签（v-show 常驻挂载，切回时重新拉一次） */
  active?: boolean
}>()

const emit = defineEmits<{ (e: 'close'): void }>()

const { t, locale } = useI18n()

const config = ref<any>(null)
/** 任务列表行的本地实时副本：props.task 是打开页签那一刻的快照，之后由控制器推送的增量刷新 */
const liveRow = ref<any>({ ...(props.task || {}) })
const profiles = ref<any[]>([])
const loading = ref(false)
const showRaw = ref(false)
const copiedIde = ref(false)
const polling = ref(false)
const lastUpdated = ref('')
const expanded = ref<Record<string, boolean>>({})
let copiedIdeTimer: any = null
const unsubscribers: Array<() => void> = []
let loadingTimer: any = null
let pollTimer: any = null

const taskIde = computed(() => String(props.task?.TaskIde || config.value?.TaskIde || ''))
const taskName = computed(() => String(config.value?.TaskName || props.task?.TaskName || taskIde.value || ''))

/** 库中实时统计列：配置快照里可能是保存时的旧值/零值，始终以任务列表行为准 */
const LIVE_STAT_KEYS: string[] = [
  'TaskStatus', 'ScanProgress', 'CurrentConcurrency', 'HttpReqPackNum',
  'Critical', 'High', 'Medium', 'Low', 'Info', 'False', 'Fixed', 'Ignore',
  'AiStatus', 'AiProgress', 'AiEnabled', 'ScanStartTime', 'ScanStartEndTime',
  'ScanError', 'PauseReason', 'AutoCrawlDone', 'AutoCrawlVisited', 'AutoCrawlAccepted',
]

/** 配置到手前用任务列表行打底；到手后配置逐项覆盖，但实时统计列优先取任务列表行 */
const cfg = computed<any>(() => {
  const merged: any = { ...(props.task || {}), ...(config.value || {}) }
  for (const key of LIVE_STAT_KEYS) {
    const tv = liveRow.value?.[key]
    if (tv !== undefined && tv !== null) merged[key] = tv
  }
  return merged
})

const TASK_STATUS_KEY: Record<number, string> = {
  0: 'TaskList.Page.Status.Stopped',
  1: 'TaskList.Page.Status.Waiting',
  2: 'TaskList.Page.Status.Scanning',
  3: 'TaskList.Page.Status.Paused',
  4: 'TaskList.Page.Status.Completed',
  5: 'TaskList.Page.Status.Queuing',
  6: 'TaskList.Page.Status.Error',
  7: 'TaskList.Page.Status.Cancelled',
  8: 'TaskList.Page.Status.Suspended',
}
const taskStatusText = computed(() => {
  const n = Number(cfg.value?.TaskStatus)
  return TASK_STATUS_KEY[n] ? t(TASK_STATUS_KEY[n]) : (cfg.value?.TaskStatus === undefined ? '' : String(cfg.value.TaskStatus))
})

/** 任务是否仍在变化（扫描/排队/暂停/挂起/等待调度，或 AI 仍在执行）——决定是否轮询 */
const taskActive = computed<boolean>(() => {
  const s = Number(cfg.value?.TaskStatus)
  if ([1, 2, 3, 5, 8].includes(s)) return true
  return [1, 2].includes(Number(cfg.value?.AiStatus ?? 0))
})
/** 任务已终结（完成/停止/异常/取消）：控制器此时已清空节点进度与实际下发 POC */
const taskFinished = computed<boolean>(() => [0, 4, 6, 7].includes(Number(cfg.value?.TaskStatus)))

const taskTypeText = computed(() => {
  const tt = String(cfg.value?.TaskType || '')
  if (tt === 'scheduled') return t('TaskList.Page.TaskType.Scheduled')
  if (!tt || tt === 'normal') return t('TaskList.Page.TaskType.Normal')
  return tt
})

const scanCategoryText = computed(() => {
  const c = String(cfg.value?.ScanCategory || 'web').toLowerCase()
  if (c === 'host') return t('TaskList.Page.Category.Host')
  if (c === 'web') return t('TaskList.Page.Category.Web')
  return c
})

const PRIORITY_KEY: Record<string, string> = {
  urgent: 'common.levelUrgent',
  high: 'common.levelHigh',
  medium: 'common.levelMedium',
  low: 'common.levelLow',
}
const priorityKey = computed(() => {
  const p = String(cfg.value?.ScanPriority || 'medium').toLowerCase()
  return PRIORITY_KEY[p] ? p : 'medium'
})
const priorityText = computed(() => {
  const p = String(cfg.value?.ScanPriority || '')
  if (!p) return '—'
  return PRIORITY_KEY[p] ? t(PRIORITY_KEY[p]) : p
})

const AI_STATUS_KEY: Record<number, string> = {
  0: 'TaskDetailView.AiStatus.None',
  1: 'TaskDetailView.AiStatus.Queuing',
  2: 'TaskDetailView.AiStatus.Running',
  3: 'TaskDetailView.AiStatus.Done',
  4: 'TaskDetailView.AiStatus.Failed',
  5: 'TaskDetailView.AiStatus.Stopped',
}
const aiStatusText = computed(() => {
  const n = Number(cfg.value?.AiStatus ?? 0)
  return AI_STATUS_KEY[n] ? t(AI_STATUS_KEY[n]) : String(cfg.value?.AiStatus ?? '—')
})
const aiEnabled = computed(() => {
  if (cfg.value?.AiEnabled !== undefined && cfg.value?.AiEnabled !== null) return !!cfg.value.AiEnabled
  return !!cfg.value?.AiSettings?.Enabled
})

const fmtTime = (iso: any): string => {
  if (!iso) return '—'
  const d = new Date(iso)
  if (isNaN(d.getTime()) || d.getFullYear() <= 1) return '—'
  return d.toLocaleString(undefined, { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit' })
}
const fmtUnix = (sec: any): string => {
  const n = Number(sec)
  if (!Number.isFinite(n) || n <= 0) return '—'
  return fmtTime(new Date(n * 1000))
}

const durationText = computed(() => {
  const s = cfg.value?.ScanStartTime, e = cfg.value?.ScanStartEndTime
  if (!s || !e) return '—'
  const ts = new Date(s).getTime(), te = new Date(e).getTime()
  if (!Number.isFinite(ts) || !Number.isFinite(te) || new Date(s).getFullYear() <= 1 || new Date(e).getFullYear() <= 1) return '—'
  // 进行中的任务：结束时间列还不是真实结束时刻，不显示时长
  if (taskActive.value) return '—'
  const mins = Math.floor((te - ts) / 60000)
  if (mins < 0) return '—'
  return t('common.durationHm', { h: Math.floor(mins / 60), m: mins % 60 })
})

/** 三态开关（true/false/nil=默认；defaultOn 指定 nil 的语义） */
const triState = (v: any, defaultOn: boolean = true): string => {
  if (v === null || v === undefined) return defaultOn ? t('TaskDetailView.DefaultOn') : t('common.disabledState')
  return v ? t('common.enabledState') : t('common.disabledState')
}

const yesNo = (v: any): string => v ? t('common.yes') : t('common.no')

// ── 枚举值 → 文案 ───────────────────────────────────────────
const SITE_LANG_SHOW: Record<string, string> = {
  php: 'PHP', java: 'Java', jsp: 'JSP', aspx: 'ASPX', asp: 'ASP', dotnet: '.NET', go: 'Go', python: 'Python',
}
const siteLangText = (v: any): string => {
  const s = String(v || '').trim().toLowerCase()
  if (!s) return t('common.siteLangAuto')
  if (s === 'unknown') return t('common.siteLangUnknown')
  return SITE_LANG_SHOW[s] || String(v)
}
const FP_MODE_KEY: Record<string, string> = {
  '': 'common.fingerprintFilterInherit',
  off: 'common.fingerprintFilterOff',
  'dry-run': 'common.fingerprintFilterDryRun',
  on: 'common.fingerprintFilterOn',
}
const fingerprintFilterModeText = computed(() => {
  const m = String(cfg.value?.FingerprintFilterMode ?? '').toLowerCase()
  return FP_MODE_KEY[m] ? t(FP_MODE_KEY[m]) : (m || '—')
})
/** 主动探测为指针三态：nil=跟随节点配置（默认开） */
const activeProbeOn = computed<boolean>(() => cfg.value?.FingerprintActiveProbe !== false)
const incremental = computed<boolean>(() => !!(cfg.value?.isIncrementalScan || cfg.value?.IsIncrementalScan))
const specialFlagText = computed(() => {
  const s = String(cfg.value?.SpecialFlag || '')
  if (s === 'user') return t('TaskDetailView.SpecialFlag.UserImmediate')
  if (s === 'check') return t('TaskDetailView.SpecialFlag.Check')
  return s
})
const pauseReasonText = computed(() => {
  const r = String(cfg.value?.PauseReason || '')
  if (r === 'manual') return t('TaskDetailView.Reason.Manual')
  if (r === 'schedule') return t('TaskDetailView.Reason.Schedule')
  return r
})

const progressPercent = computed<number>(() => {
  const s = String(cfg.value?.ScanProgress || '')
  const n = parseInt(s, 10)
  if (!Number.isFinite(n)) return 0
  return Math.max(0, Math.min(100, n))
})

// ── 实时统计数据 ─────────────────────────────────────────────
const httpReqCount = computed<number>(() => {
  const n = Number(cfg.value?.HttpReqPackNum ?? cfg.value?.HttpRequest ?? 0)
  return Number.isFinite(n) ? n : 0
})

const vulnStats = computed(() => {
  const c = cfg.value || {}
  const num = (k: string) => {
    const n = Number(c[k] || 0)
    return Number.isFinite(n) ? n : 0
  }
  return {
    critical: num('Critical'),
    high: num('High'),
    medium: num('Medium'),
    low: num('Low'),
    info: num('Info'),
    false: num('False'),
    fixed: num('Fixed'),
    ignore: num('Ignore'),
  }
})
const vulnTotal = computed<number>(() => {
  const s = vulnStats.value
  return s.critical + s.high + s.medium + s.low + s.fixed
})

/**
 * 扫描模板数（SelectedVulNum）：
 * 后端列/配置快照在部分历史任务里恒为 0（例如用模板+选择历史勾选 POC 的任务），
 * 回退从 SelectedVulnIds / AllScanPoc / SelectionHistory(AddVulnArr、AddVulnMap) 推导去重数量。
 */
const selectedVulCount = computed<number>(() => {
  const direct = Number(cfg.value?.SelectedVulNum || 0)
  if (Number.isFinite(direct) && direct > 0) return direct
  const ids = new Set<string>()
  const pushIds = (arr: any) => {
    if (Array.isArray(arr)) arr.forEach((x: any) => { if (x !== null && x !== undefined && String(x)) ids.add(String(x)) })
  }
  pushIds(cfg.value?.SelectedVulnIds)
  pushIds(cfg.value?.AllScanPoc)
  const sh = cfg.value?.VulnTemplateCalc?.SelectionHistory
  if (Array.isArray(sh)) {
    for (const h of sh) {
      pushIds(h?.AddVulnArr)
      if (h?.AddVulnMap && typeof h.AddVulnMap === 'object') {
        for (const k of Object.keys(h.AddVulnMap)) ids.add(k)
      }
    }
  }
  return ids.size
})
const selectedVulDerived = computed<boolean>(() => {
  const direct = Number(cfg.value?.SelectedVulNum || 0)
  return !(Number.isFinite(direct) && direct > 0) && selectedVulCount.value > 0
})

/** 内置「全量漏洞模版」的两种固定标识（新短 ID + 2026-12-26 前的旧长 ID），显示为本地化名称 */
const DEFAULT_TPL_IDES = ['tpl-default', 'tpl-00000000-0000-0000-0000-00000default']
const templateName = computed<string>(() => {
  const ide = String(cfg.value?.VulnTemplateCalc?.TemplateIde || '')
  if (!ide) return '—'
  if (DEFAULT_TPL_IDES.includes(ide)) return t('TaskDetailView.F.DefaultTemplate')
  return ide
})

const idCountText = (arr: any): string => {
  const n = Array.isArray(arr) ? arr.length : 0
  return t('TaskDetailView.Unit.Count', { n })
}

const scanDomains = computed<string[]>(() => {
  const raw = String(cfg.value?.ScanDomain || '')
  const out: string[] = []
  for (const part of raw.split(',')) {
    const s = part.trim()
    if (s && !out.includes(s)) out.push(s)
  }
  return out
})

const urlRowIds = computed<string[]>(() => {
  const c = cfg.value || {}
  const set = new Set<string>()
  for (const arr of [c.HttpSelectedScanUrlRowIde, c.SSESelectedScanUrlRowIde, c.WsSelectedScanUrlRowIde, c.SelectedScanUrlRowIds]) {
    if (Array.isArray(arr)) arr.forEach((x: any) => { if (x) set.add(String(x)) })
  }
  return Array.from(set)
})
const urlRowCount = computed<number>(() => urlRowIds.value.length)

const scanNodeArr = computed<any[]>(() => Array.isArray(cfg.value?.ScanNodeArr) ? cfg.value.ScanNodeArr : [])
const engineName = computed(() => {
  const arr = scanNodeArr.value
  const hit = arr.find((n: any) => n?.NodeUUID && n.NodeUUID === cfg.value?.SelectedEngine)
  return hit?.NodeName || ''
})
const engineIP = computed(() => {
  const arr = scanNodeArr.value
  const hit = arr.find((n: any) => n?.NodeUUID && n.NodeUUID === cfg.value?.SelectedEngine)
  return hit?.NodeIP || ''
})
const engineLabel = computed(() => {
  const ide = String(cfg.value?.SelectedEngine || '')
  if (!ide) return ''
  return engineName.value ? `${engineName.value} (${ide})` : ide
})
const nodeName = (uuid: string): string => {
  const hit = scanNodeArr.value.find((n: any) => n?.NodeUUID && n.NodeUUID === uuid)
  return hit?.NodeName || uuid
}

const protocolHeaderText = computed(() => {
  const s = String(cfg.value?.DefaultCustomProtocolHeader || '').trim()
  if (!s) return '—'
  return s.split(String.fromCharCode(13)).join('').split(String.fromCharCode(10)).map((x) => x.trim()).filter(Boolean).join(' ; ') || '—'
})

const selectionHistoryText = computed(() => {
  const sh = cfg.value?.VulnTemplateCalc?.SelectionHistory
  if (!Array.isArray(sh) || !sh.length) return ''
  return sh.map((h: any) => {
    const parts: string[] = []
    if (h?.SelectAll) parts.push(t('TaskDetailView.Hist.SelectAll'))
    if (h?.AddVulnArr?.length) parts.push(t('TaskDetailView.Hist.Add', { n: h.AddVulnArr.length }))
    if (h?.SubVulnArr?.length) parts.push(t('TaskDetailView.Hist.Sub', { n: h.SubVulnArr.length }))
    if (h?.SearchKey) parts.push(t('TaskDetailView.Hist.Search', { k: h.SearchKey }))
    if (h?.IsScopeTemplateOnly) parts.push(t('TaskDetailView.Hist.Scope'))
    if (h?.IsGlobalAdjustment) parts.push(t('TaskDetailView.Hist.Global'))
    return parts.length ? parts.join(' · ') : '—'
  }).join('  |  ')
})

const ruleCountText = computed(() => {
  const ids = cfg.value?.AiSettings?.AuditSettings?.RuleIds
  // 规则清单为空 = 全部启用规则（与代码审计设置口径一致）
  if (!Array.isArray(ids) || !ids.length) return t('TaskDetailView.Ai.AllRules')
  return t('TaskDetailView.Unit.Count', { n: ids.length })
})

// ── 列表字段（AssignPoc 等：控制器存的是 | 或逗号分隔的字符串；SkippedPoc 可能是字符串或数组） ──
const toList = (v: any): string[] => {
  if (Array.isArray(v)) return v.map((x) => String(x).trim()).filter(Boolean)
  if (typeof v !== 'string') return []
  return v.split(/[|,\s]+/).map((x) => x.trim()).filter(Boolean)
}
const listLen = (v: any): number => toList(v).length

const progressRows = computed<any[]>(() => {
  const sp = cfg.value?.ScanningProgress
  if (!sp || typeof sp !== 'object') return []
  return Object.keys(sp).map((node) => ({ node, ...sp[node] }))
})
const skippedTotal = computed<number>(() => progressRows.value.reduce((n, r) => n + toList(r.SkippedPoc).length, 0))

function toggle(key: string): void {
  expanded.value[key] = !expanded.value[key]
}

// ── 站点指纹画像 ─────────────────────────────────────────────
const profileMap = computed<Record<string, any>>(() => {
  const m: Record<string, any> = {}
  for (const p of profiles.value || []) {
    if (p?.Domain) m[String(p.Domain)] = p
  }
  return m
})
/** 画像按缓存里的原始域名返回（带协议头），与任务域名做去斜杠/协议前缀的宽松匹配 */
const profileOf = (domain: string): any => {
  const m = profileMap.value
  if (m[domain]) return m[domain]
  const bare = domain.replace(/^https?:\/\//i, '').replace(/\/+$/, '')
  for (const k of Object.keys(m)) {
    if (k.replace(/^https?:\/\//i, '').replace(/\/+$/, '') === bare) return m[k]
  }
  return { Domain: domain, HasData: false }
}
const seg = (s: any): string[] => {
  const zh = Array.isArray(s?.Names) ? s.Names : []
  // 英文界面优先英文显示名（控制器 2026-12-26 起回包带 NamesEn；旧控制器没有则回退中文名）
  const en = Array.isArray(s?.NamesEn) ? s.NamesEn : []
  return (locale.value === 'cn' || !en.length ? zh : en).map((x: any) => String(x))
}
const identifiedCount = computed<number>(() => scanDomains.value.filter((d) => !!profileOf(d).HasData).length)
const profileChainOf = (domain: string) => {
  const p = profileOf(domain)
  return {
    main: (p.MainChain || []).map((s: any) => ({ dim: s.Dim, names: seg(s) })),
    badges: (p.Badges || []).map((s: any) => ({ dim: s.Dim, names: seg(s) })),
  }
}
const profileLangOf = (domain: string): string => {
  const lang = (profileOf(domain).MainChain || []).find((s: any) => s.Dim === 'lang')
  return lang ? seg(lang).join(' / ') : ''
}

const prettyRaw = computed(() => {
  try { return JSON.stringify(cfg.value || {}, null, 2) } catch { return '{}' }
})
const rawSizeText = computed(() => {
  const n = prettyRaw.value.length
  return n > 1024 ? (n / 1024).toFixed(1) + ' KB' : n + ' B'
})

function copyIde(): void {
  const val = taskIde.value
  if (!val) return
  try {
    if (navigator?.clipboard?.writeText) navigator.clipboard.writeText(val).catch(() => {})
  } catch { /* ignore */ }
  copiedIde.value = true
  if (copiedIdeTimer) clearTimeout(copiedIdeTimer)
  copiedIdeTimer = setTimeout(() => { copiedIde.value = false }, 1200)
}

function handleClose(): void {
  emit('close')
}

function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'Escape' && props.active) emit('close')
}

function requestConfig(first: boolean = false): void {
  if (!taskIde.value) return
  if (first) {
    loading.value = true
    if (loadingTimer) clearTimeout(loadingTimer)
    loadingTimer = setTimeout(() => { loading.value = false; loadingTimer = null }, 10000)
  }
  try {
    const payload = JSON.stringify({ CommandA: 'GetTaskDetails', TaskIde: taskIde.value, Data: {} })
    window.api?.TcpSend('MainGui', 'GetTaskDetails', '', '', payload)
      .catch((err: any) => console.error('[TaskDetailView] 请求任务详情失败:', err))
  } catch (err) {
    console.error('[TaskDetailView] 请求任务详情异常:', err)
  }
}

/** 拉取该任务各域名的站点指纹画像（控制器缓存，读取廉价，可与配置同频刷新） */
function requestProfiles(): void {
  const domains = scanDomains.value
  if (!taskIde.value || !domains.length) return
  try {
    const payload = JSON.stringify({ CommandA: 'FingerProfileLookup', TaskIde: taskIde.value, Data: { TaskIde: taskIde.value, Domains: domains } })
    window.api?.TcpSend('MainGui', 'FingerProfileLookup', '', '', payload)
      .catch((err: any) => console.error('[TaskDetailView] 请求指纹画像失败:', err))
  } catch (err) {
    console.error('[TaskDetailView] 请求指纹画像异常:', err)
  }
}

function reload(): void {
  requestConfig(true)
  requestProfiles()
}

function decodeMsg(data: any): any {
  try {
    let str = ''
    if (typeof data === 'string') str = data
    else if (data instanceof Uint8Array || Array.isArray(data)) str = new TextDecoder('utf-8').decode(new Uint8Array(data))
    else if (data && typeof data === 'object') return data
    else return null
    return safeParseMessage(str)
  } catch { return null }
}

function handleConfigTcp(_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void {
  if (commStr2 !== 'NewWebTaskConfig') return
  try {
    const msg = decodeMsg(data)
    if (!msg?.Data) return
    const incoming = String(msg.Data.TaskIde || msg.TaskIde || '')
    if (!incoming || incoming !== taskIde.value) return
    config.value = msg.Data
    loading.value = false
    lastUpdated.value = fmtTime(new Date())
    if (loadingTimer) { clearTimeout(loadingTimer); loadingTimer = null }
  } catch (err) {
    console.error('[TaskDetailView] 处理任务详情失败:', err)
  }
}

function handleProfileTcp(_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void {
  if (commStr2 !== 'FingerProfileLookup') return
  try {
    const msg = decodeMsg(data)
    const d = msg?.Data
    const ide = String(d?.TaskIde || msg?.TaskIde || '')
    if (!d || (ide && ide !== taskIde.value)) return
    profiles.value = Array.isArray(d.Profiles) ? d.Profiles : []
  } catch (err) {
    console.error('[TaskDetailView] 处理指纹画像失败:', err)
  }
}

/**
 * 任务列表行增量：控制器在进度上报落库后推 OneTaskListData（单行），任务列表整页回包为 TaskListData。
 * 只认本任务的行，合并进 liveRow（实时统计列以它为准）。
 */
function handleRowTcp(_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void {
  if (commStr2 !== 'OneTaskListData' && commStr2 !== 'TaskListData') return
  const msg = decodeMsg(data)
  if (!msg) return
  let row: any = null
  if (commStr2 === 'OneTaskListData') {
    if (msg.Data && typeof msg.Data === 'object' && String(msg.Data.TaskIde) === taskIde.value) row = msg.Data
  } else if (Array.isArray(msg.TaskListData)) {
    row = msg.TaskListData.find((r: any) => String(r?.TaskIde) === taskIde.value) || null
  }
  if (!row) return
  const patch = { ...row }
  delete patch._patch
  liveRow.value = { ...liveRow.value, ...patch }
  lastUpdated.value = fmtTime(new Date())
}

/** 轮询只在「页签可见 + 任务仍在变化」时进行；终结态任务只靠推送与手动刷新 */
function syncPolling(): void {
  if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
  polling.value = false
  if (!props.active || !taskActive.value) return
  polling.value = true
  pollTimer = setInterval(() => { requestConfig(); requestProfiles() }, 4000)
}

onMounted(() => {
  // tcpBus 是全量扇出（每条帧都会触发所有订阅者），回调内部按二级指令与 TaskIde 二次过滤
  unsubscribers.push(tcpBus.on('NewWebTaskConfig', handleConfigTcp))
  unsubscribers.push(tcpBus.on('FingerProfileLookup', handleProfileTcp))
  unsubscribers.push(tcpBus.on('OneTaskListData', handleRowTcp))
  unsubscribers.push(tcpBus.on('TaskListData', handleRowTcp))
  window.addEventListener('keydown', onKeydown)
  requestConfig(true)
  requestProfiles()
  syncPolling()
})

onUnmounted(() => {
  for (const off of unsubscribers) off()
  unsubscribers.length = 0
  window.removeEventListener('keydown', onKeydown)
  if (loadingTimer) clearTimeout(loadingTimer)
  if (copiedIdeTimer) clearTimeout(copiedIdeTimer)
  if (pollTimer) clearInterval(pollTimer)
})

watch(() => props.active, (v: boolean) => { if (v) { requestConfig(); requestProfiles() } syncPolling() })
watch([taskActive], () => syncPolling())
watch(() => props.task?.TaskIde, (n: any, o: any) => {
  if (n && n !== o) {
    config.value = null
    liveRow.value = { ...(props.task || {}) }
    requestConfig(true)
  }
})
</script>

<style scoped>
.tdv-root { display: flex; flex-direction: column; height: 100%; min-height: 0; overflow: hidden; background: #f1f5f9; }

/* 顶部英雄栏 */
.tdv-hero {
  display: flex; align-items: center; justify-content: space-between; gap: 14px;
  padding: 12px 18px; flex-shrink: 0;
  background: linear-gradient(135deg, #ffffff 0%, #f8fafc 60%, #eef2ff 100%);
  border-bottom: 1px solid #e2e8f0;
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.05);
}
.tdv-hero-left { display: flex; align-items: center; gap: 14px; min-width: 0; flex: 1; }
.tdv-back-btn {
  display: inline-flex; align-items: center; gap: 6px; flex-shrink: 0;
  padding: 6px 12px; border: 1px solid #cbd5e1; border-radius: 8px;
  background: #fff; color: #334155; font-size: 12px; font-weight: 600; cursor: pointer;
  transition: all 0.15s ease; white-space: nowrap;
}
.tdv-back-btn:hover { border-color: #6366f1; color: #4f46e5; background: #eef2ff; }
.tdv-hero-title { min-width: 0; display: flex; flex-direction: column; gap: 5px; }
.tdv-title-row { display: flex; align-items: center; gap: 9px; min-width: 0; flex-wrap: wrap; }
.tdv-kicker {
  font-size: 10px; font-weight: 700; letter-spacing: 1px; color: #fff; background: #6366f1;
  padding: 2px 8px; border-radius: 5px; flex-shrink: 0;
}
.tdv-task-name {
  margin: 0; font-size: 16px; font-weight: 700; color: #0f172a;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; max-width: 100%;
}
.tdv-sub-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; min-width: 0; }
.tdv-ide-chip {
  display: inline-flex; align-items: center; gap: 6px; padding: 2px 8px; max-width: 100%;
  border: 1px solid #e2e8f0; border-radius: 6px; background: #f8fafc; cursor: pointer;
  font-size: 11px; color: #475569; transition: all 0.15s ease; min-width: 0;
}
.tdv-ide-chip:hover { border-color: #a5b4fc; background: #eef2ff; color: #4338ca; }
.tdv-ide-chip code { font-family: Consolas, monospace; color: #1e293b; overflow: hidden; text-overflow: ellipsis; }
.tdv-ide-key { color: #94a3b8; font-weight: 600; white-space: nowrap; }
.tdv-copied { color: #16a34a; font-weight: 700; }
.tdv-meta-pill {
  font-size: 11px; color: #475569; background: #f1f5f9; border: 1px solid #e2e8f0;
  padding: 2px 8px; border-radius: 6px; white-space: nowrap;
}
.tdv-loading-pill { font-size: 11px; color: #4f46e5; background: #eef2ff; padding: 2px 8px; border-radius: 6px; animation: tdv-pulse 1.2s infinite; white-space: nowrap; }
.tdv-live-pill { font-size: 11px; color: #15803d; background: #dcfce7; padding: 2px 8px; border-radius: 6px; white-space: nowrap; }
@keyframes tdv-pulse { 0%,100% { opacity: 1; } 50% { opacity: 0.55; } }

.tdv-status { font-size: 11px; font-weight: 700; padding: 2px 10px; border-radius: 999px; background: #e2e8f0; color: #475569; flex-shrink: 0; white-space: nowrap; }
.tdv-status.st-2 { background: #dbeafe; color: #1d4ed8; }
.tdv-status.st-4 { background: #dcfce7; color: #15803d; }
.tdv-status.st-6 { background: #fee2e2; color: #b91c1c; }
.tdv-status.st-8 { background: #fef3c7; color: #b45309; }
.tdv-status.st-3 { background: #fef3c7; color: #92400e; }
.tdv-status.st-5 { background: #e0e7ff; color: #4338ca; }
.tdv-priority { font-size: 10px; font-weight: 700; padding: 2px 8px; border-radius: 999px; flex-shrink: 0; white-space: nowrap; }
.tdv-priority.pr-urgent { background: #fee2e2; color: #991b1b; }
.tdv-priority.pr-high { background: #fee2e2; color: #dc2626; }
.tdv-priority.pr-medium { background: #ffedd5; color: #c2410c; }
.tdv-priority.pr-low { background: #dcfce7; color: #15803d; }

.tdv-hero-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.tdv-btn {
  display: inline-flex; align-items: center; gap: 5px; border: 1px solid #cbd5e1;
  background: #fff; color: #334155; padding: 6px 12px; border-radius: 8px;
  cursor: pointer; font-size: 12px; font-weight: 600; transition: all 0.15s ease; white-space: nowrap;
}
.tdv-btn:hover:not(:disabled) { background: #f8fafc; border-color: #94a3b8; }
.tdv-btn:disabled { opacity: 0.5; cursor: default; }
.tdv-btn-close { border-color: #fecaca; color: #b91c1c; background: #fff; }
.tdv-btn-close:hover { background: #fef2f2; border-color: #f87171; }

/* 滚动内容区：显式 min-height:0 + flex-basis 0，保证高度被父级约束后在本区滚动 */
.tdv-body {
  flex: 1 1 0; min-height: 0; overflow-y: auto; overflow-x: hidden;
  padding: 14px 18px 22px; display: flex; flex-direction: column; gap: 12px;
  overscroll-behavior: contain;
}
.tdv-body::-webkit-scrollbar { width: 10px; }
.tdv-body::-webkit-scrollbar-track { background: transparent; }
.tdv-body::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 5px; border: 2px solid #f1f5f9; }
.tdv-body::-webkit-scrollbar-thumb:hover { background: #94a3b8; }
/* 根因修复（2026-12-26）：滚动区是纵向 flex 容器，卡片带 overflow:hidden 时作为 flex 子项
   min-height 被当作 0，会被整体压扁到容器高度以内——内容被卡片裁掉、滚动区永远不溢出
   （表现为"文字超出卡片、无法滚动、底部卡片显示不全"）。子项一律不收缩，撑出滚动条。 */
.tdv-body > * { flex-shrink: 0; }
.tdv-updated { font-size: 11px; color: #94a3b8; }

/* KPI 区：自适应换行，窄窗口不再挤压 */
.tdv-kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(230px, 1fr)); gap: 12px; }
.tdv-kpi {
  background: #fff; border: 1px solid #e2e8f0; border-radius: 12px; padding: 12px 14px;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04); min-width: 0; max-width: 100%; overflow: hidden;
  display: flex; flex-direction: column; gap: 6px;
}
.tdv-kpi-vuln { background: linear-gradient(135deg, #ffffff 0%, #fef2f2 100%); border-color: #fecaca; }
.tdv-kpi-top { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.tdv-kpi-label { font-size: 11px; font-weight: 700; color: #64748b; letter-spacing: 0.3px; }
.tdv-kpi-icon { display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 24px; border-radius: 7px; flex-shrink: 0; }
.tdv-kpi-icon.icon-vuln { background: #fee2e2; color: #dc2626; }
.tdv-kpi-icon.icon-req { background: #dbeafe; color: #2563eb; }
.tdv-kpi-icon.icon-tpl { background: #ede9fe; color: #7c3aed; }
.tdv-kpi-icon.icon-time { background: #dcfce7; color: #16a34a; }
.tdv-kpi-value { font-size: 22px; font-weight: 800; color: #0f172a; line-height: 1.2; display: flex; align-items: baseline; gap: 6px; flex-wrap: wrap; overflow-wrap: anywhere; }
.tdv-kpi-value-time { font-size: 18px; }
.tdv-kpi-vuln .tdv-kpi-value { color: #dc2626; }
.tdv-kpi-sub { font-size: 11px; color: #64748b; white-space: normal; overflow-wrap: anywhere; }
.tdv-kpi-sub b { color: #334155; }
.tdv-kpi-chips { display: flex; flex-wrap: wrap; gap: 4px; }
.chip { font-size: 10px; font-weight: 700; padding: 1px 6px; border-radius: 5px; white-space: nowrap; }
.chip.c-critical { background: #A32D2D; color: #fff; }
.chip.c-high { background: #ef4444; color: #fff; }
.chip.c-medium { background: #f97316; color: #fff; }
.chip.c-low { background: #eab308; color: #1e293b; }
.chip.c-info { background: #0dcaf0; color: #083344; }
.chip.c-fixed { background: #1c5fb8; color: #fff; }
.chip.c-muted { background: #e2e8f0; color: #475569; }
.tdv-derived-tag { font-size: 10px; font-weight: 600; color: #7c3aed; background: #ede9fe; padding: 1px 6px; border-radius: 999px; white-space: nowrap; }

/* 卡片 */
.tdv-card { background: #fff; border: 1px solid #e2e8f0; border-radius: 12px; overflow: hidden; box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04); min-width: 0; }
.tdv-card-head {
  display: flex; align-items: center; gap: 8px; padding: 10px 14px; flex-wrap: wrap;
  background: linear-gradient(180deg, #f8fafc 0%, #f1f5f9 100%);
  border-bottom: 1px solid #e2e8f0; font-size: 12px; font-weight: 700; color: #334155;
}
.tdv-card-icon { display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 24px; border-radius: 7px; background: #e0e7ff; color: #4f46e5; flex-shrink: 0; }
.tdv-card-title { flex: 1; min-width: 0; }
.tdv-card-count { font-size: 11px; font-weight: 600; color: #64748b; background: #fff; border: 1px solid #e2e8f0; padding: 1px 8px; border-radius: 999px; white-space: normal; overflow-wrap: anywhere; max-width: 100%; }
.tdv-clickable { cursor: pointer; user-select: none; }
.tdv-clickable:hover { background: #eef2ff; }

/* 键值网格：列宽 minmax(0,1fr) 防止长值把网格撑破；值允许换行 */
.tdv-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px 18px; padding: 12px 14px; }
.tdv-grid-3 { grid-template-columns: repeat(3, minmax(0, 1fr)); }
@media (max-width: 1400px) { .tdv-grid-3 { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 900px) { .tdv-grid, .tdv-grid-3 { grid-template-columns: minmax(0, 1fr); } }
.tdv-item {
  display: grid; grid-template-columns: minmax(110px, max-content) minmax(0, 1fr); gap: 8px;
  font-size: 12px; align-items: baseline; min-width: 0; padding: 3px 6px; border-radius: 6px; transition: background 0.12s ease;
}
.tdv-item:hover { background: #f8fafc; }
.tdv-item-full { grid-column: 1 / -1; }
.tdv-item .k {
  color: #64748b; min-width: 0; max-width: 220px; white-space: normal; overflow-wrap: anywhere; line-height: 1.5;
}
.tdv-item .v { color: #0f172a; font-weight: 600; min-width: 0; white-space: normal; overflow-wrap: anywhere; word-break: break-word; line-height: 1.5; display: inline-flex; flex-wrap: wrap; align-items: center; gap: 4px 6px; }
.tdv-item .v:empty::after { content: '—'; }
.tdv-item .v.mono, .mono { font-family: Consolas, monospace; font-size: 11.5px; }
.selectable { user-select: text; }
.error-text { color: #dc2626 !important; }
.tdv-muted { color: #94a3b8; font-weight: 500; }
.tdv-id-note { display: block; width: 100%; color: #94a3b8; font-weight: 500; font-size: 11px; overflow-wrap: anywhere; }

.tdv-status-inline { font-weight: 700; padding: 1px 8px; border-radius: 999px; font-size: 11px; background: #e2e8f0; color: #475569; white-space: nowrap; }
.tdv-status-inline.st-2 { background: #dbeafe; color: #1d4ed8; }
.tdv-status-inline.st-4 { background: #dcfce7; color: #15803d; }
.tdv-status-inline.st-6 { background: #fee2e2; color: #b91c1c; }
.tdv-status-inline.st-3 { background: #fef3c7; color: #92400e; }
.tdv-status-inline.st-5 { background: #e0e7ff; color: #4338ca; }
.tdv-priority-inline { font-weight: 700; padding: 1px 8px; border-radius: 999px; font-size: 11px; white-space: nowrap; }
.tdv-priority-inline.pr-urgent { background: #fee2e2; color: #991b1b; }
.tdv-priority-inline.pr-high { background: #fee2e2; color: #dc2626; }
.tdv-priority-inline.pr-medium { background: #ffedd5; color: #c2410c; }
.tdv-priority-inline.pr-low { background: #dcfce7; color: #15803d; }

.tdv-bool { display: inline-flex; align-items: center; gap: 4px; font-size: 11px; font-weight: 700; padding: 1px 8px; border-radius: 999px; white-space: nowrap; }
.tdv-bool::before { content: ''; width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.tdv-bool.on { background: #dcfce7; color: #15803d; }
.tdv-bool.off { background: #f1f5f9; color: #64748b; }

.tdv-progress-inline { display: inline-flex; width: 90px; height: 6px; border-radius: 999px; background: #e2e8f0; overflow: hidden; vertical-align: middle; margin-right: 6px; flex-shrink: 0; }
.tdv-progress-bar { display: block; height: 100%; border-radius: 999px; background: linear-gradient(90deg, #6366f1, #22c55e); transition: width 0.3s ease; }
.tdv-progress-text { font-weight: 700; }

.tdv-tag-list { display: flex; flex-wrap: wrap; gap: 5px; }
.tdv-domain-chip { display: inline-flex; align-items: center; padding: 2px 9px; border-radius: 6px; background: #eff6ff; border: 1px solid #bfdbfe; color: #1d4ed8; font-size: 11.5px; font-weight: 600; cursor: text; max-width: 100%; overflow-wrap: anywhere; }
.tdv-id-chip { display: inline-flex; align-items: center; padding: 2px 8px; border-radius: 6px; background: #f1f5f9; border: 1px solid #e2e8f0; color: #334155; font-size: 11px; cursor: text; max-width: 100%; overflow-wrap: anywhere; }
.tdv-id-chip-warn { background: #fffbeb; border-color: #fde68a; color: #b45309; }
.tdv-node-chip { display: inline-flex; align-items: center; gap: 6px; padding: 3px 10px; border-radius: 999px; background: #f8fafc; border: 1px solid #e2e8f0; font-size: 11.5px; font-weight: 600; color: #334155; max-width: 100%; overflow-wrap: anywhere; }
.tdv-node-dot { width: 7px; height: 7px; border-radius: 50%; background: #94a3b8; flex-shrink: 0; }
.tdv-node-dot.online { background: #22c55e; box-shadow: 0 0 0 2px rgba(34, 197, 94, 0.18); }
.tdv-node-ip { color: #64748b; font-weight: 500; font-family: Consolas, monospace; font-size: 11px; }

/* 站点指纹卡片 */
.tdv-fp-config { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px 18px; padding: 12px 14px 4px; }
@media (max-width: 1100px) { .tdv-fp-config { grid-template-columns: minmax(0, 1fr); } }
.tdv-fp-list { display: flex; flex-direction: column; gap: 0; padding: 4px 14px 12px; }
.tdv-fp-row { display: flex; flex-direction: column; gap: 8px; padding: 10px 2px; border-top: 1px dashed #e2e8f0; min-width: 0; }
.tdv-fp-row:first-child { border-top: none; }
.tdv-fp-domain { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; min-width: 0; }
.tdv-fp-name { font-size: 12.5px; font-weight: 700; color: #0f172a; overflow-wrap: anywhere; }
.tdv-fp-lang { font-size: 11.5px; color: #475569; }
.tdv-fp-lang b { color: #1c7c33; }
.tdv-fp-state { font-size: 10.5px; font-weight: 700; padding: 1px 8px; border-radius: 999px; background: #f1f5f9; color: #64748b; white-space: nowrap; }
.tdv-fp-state.ok { background: #dcfce7; color: #15803d; }
.tdv-fp-meta { display: flex; gap: 14px; flex-wrap: wrap; font-size: 11px; color: #94a3b8; }

.tdv-table-wrap { overflow-x: auto; max-height: 360px; overflow-y: auto; }
.tdv-table { width: 100%; border-collapse: collapse; font-size: 11.5px; }
.tdv-table th { padding: 8px 10px; text-align: left; background: #f8fafc; color: #64748b; font-weight: 700; border-bottom: 1px solid #e2e8f0; position: sticky; top: 0; z-index: 1; white-space: nowrap; }
.tdv-table td { padding: 6px 10px; border-bottom: 1px solid #f1f5f9; color: #334155; vertical-align: top; min-width: 90px; }
.tdv-table tbody tr:hover { background: #f8fafc; }
.tdv-table td.nowrap { white-space: nowrap; min-width: 150px; }
.tdv-node-name { display: block; font-weight: 700; color: #0f172a; }
.tdv-link { background: none; border: none; padding: 0; color: #4f46e5; cursor: pointer; font-size: 11.5px; font-weight: 700; white-space: nowrap; }
.tdv-link:hover { text-decoration: underline; }
.tdv-link-warn { color: #b45309; }
.tdv-cell-list { margin-top: 6px; min-width: 200px; }
.tdv-empty { padding: 14px; color: #64748b; font-size: 12px; text-align: center; line-height: 1.6; }
.tdv-empty-note { padding: 8px 14px; font-size: 11px; color: #94a3b8; border-top: 1px dashed #f1f5f9; }
.tdv-raw { margin: 0; padding: 12px 14px; font-size: 11.5px; line-height: 1.55; color: #334155; font-family: Consolas, monospace; white-space: pre; overflow: auto; max-height: 420px; user-select: text; background: #f8fafc; }
</style>
