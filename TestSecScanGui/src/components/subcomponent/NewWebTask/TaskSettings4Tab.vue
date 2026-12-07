<!-- TaskSettings4Tab.vue - 高级设置面板（扫描配置、任务控制、AI 渗透分析；
     协议头配置 2026-10-25 迁至任务设置3 TaskSettings3Tab，位于 Hosts 配置下方） -->
<template>
  <section class="settings-panel">
    <div class="settings-card">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="5 3 19 12 5 21 5 3"/></svg>
        <h3 class="card-title">{{ $t('common.taskControl') }}</h3>
      </div>
      <div class="card-body">
        <div class="action-row">
          <input v-model="props.webTaskConf.TaskName" type="text" class="form-input flex-2" :placeholder="$t('TaskSettings4Tab.TaskNamePlaceholder')">
          <input v-model="props.webTaskConf.TaskRemark" type="text" class="form-input flex-3" :placeholder="$t('TaskSettings4Tab.TaskRemarkPlaceholder')">
          <button @click="emit('SaveTask')" class="btn btn-success">{{ $t('common.save') }}</button>
          <button @click="emit('saveAndStartScan')" class="btn btn-primary">{{ $t('common.saveAndStart') }}</button>
          <button @click="showScheduleModal = true" class="btn btn-warning">{{ $t('common.addScheduledTask') }}</button>
        </div>
      </div>
    </div>
    <div class="settings-card">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg>
        <h3 class="card-title">{{ $t('common.scanConfig') }}</h3>
      </div>
      <div class="card-body">
        <div class="form-grid">
          <div class="form-item">
            <label class="form-label">{{ $t('common.scanPriority') }}</label>
            <div class="select-wrapper">
              <select v-model="props.webTaskConf.ScanPriority" class="form-select">
                <option value="urgent">{{ $t('common.levelUrgent') }}</option>
                <option value="high">{{ $t('common.levelHigh') }}</option>
                <option value="medium">{{ $t('common.levelMedium') }}</option>
                <option value="low">{{ $t('common.levelLow') }}</option>
              </select>
              <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
            </div>
          </div>
          <div class="form-item">
            <label class="form-label">{{ $t('common.maxConcurrencyCount') }}</label>
            <input v-model="props.webTaskConf.ScanConcurrency" type="number" class="form-input">
          </div>
          <div class="form-item">
            <label class="form-label">{{ $t('common.retryCount') }}</label>
            <input v-model="props.webTaskConf.RetryCount" type="number" class="form-input">
          </div>
          <div class="form-item">
            <label class="form-label">{{ $t('common.timeoutSeconds') }}</label>
            <input v-model="props.webTaskConf.Timeout" type="number" class="form-input">
          </div>
          <div class="form-item">
            <label class="form-label">{{ $t('common.pageEncodingLabel') }}<TipDot :tip="$t('TaskSettings4Tab.HintEncoding')" /></label>
            <div class="select-wrapper">
              <EncodingMenu
                  v-model="props.webTaskConf.PageEncoding"
                  :options="props.webTaskConf.EncodingGroups"
                  @update:modelValue="onEncodingChange"
              />

              <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
            </div>
          </div>
          <!-- 2026-11-03 扫描配置开关顺序（用户指定）：网站语言 → 网站指纹过滤 → 爬虫深度 →
               启用自动化爬虫 → 智能调节线程 → 定时刷新Cookie；
               「主机发现端口启用爬虫」放在「主机扫描」之前。 -->
          <!-- 2026-10-24 网站语言：自动识别（默认）/未知/用户指定——指定后节点跳过语言
               自动识别的不确定性，POC 过滤与目录字典过滤直接按它收敛 -->
          <div class="form-item">
            <label class="form-label">{{ $t('common.siteLang') }}<TipDot :tip="$t('TaskSettings4Tab.HintSiteLang')" /></label>
            <div class="select-wrapper">
              <select v-model="siteLang" class="form-input">
                <option value="">{{ $t('common.siteLangAuto') }}</option>
                <option value="unknown">{{ $t('common.siteLangUnknown') }}</option>
                <option value="php">PHP</option>
                <option value="java">Java</option>
                <option value="jsp">JSP</option>
                <option value="aspx">ASPX</option>
                <option value="asp">ASP</option>
                <option value="dotnet">.NET</option>
                <option value="go">Go</option>
                <option value="python">Python</option>
              </select>
              <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
            </div>
          </div>
          <!-- 2026-10-22 网站指纹过滤：空=跟随节点配置；on 才真实跳过 POC -->
          <div class="form-item">
            <label class="form-label">{{ $t('common.fingerprintFilter') }}<TipDot :tip="$t('TaskSettings4Tab.HintFingerprintFilter')" /></label>
            <div class="select-wrapper">
              <select v-model="fingerprintFilterMode" class="form-input">
                <option value="">{{ $t('common.fingerprintFilterInherit') }}</option>
                <option value="off">{{ $t('common.fingerprintFilterOff') }}</option>
                <option value="dry-run">{{ $t('common.fingerprintFilterDryRun') }}</option>
                <option value="on">{{ $t('common.fingerprintFilterOn') }}</option>
              </select>
              <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
            </div>
          </div>
          <div class="form-item">
            <label class="form-label">{{ $t('common.autoCrawlDepth') }}<TipDot :tip="$t('TaskSettings4Tab.HintAutoCrawlDepth')" /></label>
            <input v-model.number="autoCrawlDepth" type="number" min="1" max="10" class="form-input" :disabled="!autoCrawl && !hostPortCrawl">
          </div>
          <!-- 2026-09-20 自动化爬虫：任务首次下发时由扫描节点按勾选的 URL 爬一轮同域链接 -->
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.autoCrawl') }}<TipDot :tip="$t('TaskSettings4Tab.HintAutoCrawl')" /></label>
            <label class="modern-switch">
              <input v-model="autoCrawl" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <!-- 2026-10-21 智能调节线程（默认开启）：
               开启时扫描节点按目标健康状态自动降并发，目标恢复正常后再逐步回升；
               关闭后任务始终使用上面设置的固定并发。
               2026-11-03 位置调整：移到「启用自动化爬虫」之后（用户指定）。 -->
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.smartThreadAdjust') }}<TipDot :tip="$t('TaskSettings4Tab.HintSmartThreadAdjust')" /></label>
            <label class="modern-switch">
              <input v-model="smartThreadAdjust" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <!-- 2026-10-23 上次爬取结果（编辑任务时回填展示）：爬虫链路不再静默——
               爬到了多少条、抓了多少页、失败原因都直接显示在开关下方。
               AutoCrawlAt 为空 = 本任务还没跑过爬虫（新建任务/未启用）。 -->
          <div v-if="(autoCrawl || hostPortCrawl) && autoCrawlStatText" class="form-item">
            <label class="form-label">{{ $t('common.autoCrawlLastResult') }}</label>
            <span class="autocrawl-stat" :class="{ 'autocrawl-stat-failed': !!props.webTaskConf?.AutoCrawlFailed }">{{ autoCrawlStatText }}</span>
          </div>
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.autoRefreshCookie') }}<TipDot :tip="$t('TaskSettings4Tab.HintCookieRefresh')" /></label>
            <label class="modern-switch">
              <input v-model="props.webTaskConf.RefreshCookie" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.fingerprintActiveProbe') }}<TipDot :tip="$t('TaskSettings4Tab.HintFingerprintActiveProbe')" /></label>
            <label class="modern-switch">
              <input v-model="fingerprintActiveProbe" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <!-- 2026-11-22 版本匹配（默认开启）：站点画像识别的组件版本号按本地 CVE 漏洞库受影响
               区间自动匹配，命中生成「版本匹配」标签漏洞（扫描结果的 CVE 版本匹配徽标）。
               关闭后本任务不做 CVE 库版本匹配（Web 画像 + 混合任务的主机资产两条链路都不匹配），
               不影响 POC 扫描与其它检测。 -->
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.cveLibMatch') }}<TipDot :tip="$t('TaskSettings4Tab.HintCveLibMatch')" /></label>
            <label class="modern-switch">
              <input v-model="cveLibMatch" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.multiNodeScan') }}<TipDot :tip="$t('TaskSettings4Tab.HintMultiNode')" /></label>
            <label class="modern-switch">
              <input v-model="props.webTaskConf.ISMultiNodeScan" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.incrementalScan') }}<TipDot :tip="$t('TaskSettings4Tab.HintIncremental')" /></label>
            <label class="modern-switch">
              <input v-model="props.webTaskConf.IsIncrementalScan" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <!-- 2026-09-10 随机分配扫描节点：选中后保存任务无需选择扫描引擎，扫描时由任意可用节点拉取执行 -->
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.randomNodeAssign') }}<TipDot :tip="$t('TaskSettings4Tab.HintRandomNode')" /></label>
            <label class="modern-switch">
              <input v-model="randomAssignNode" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <!-- 2026-10-09 实时匹配敏感信息（默认关闭）：开启后扫描节点对被动的 HTTP/WebSocket/SSE
               响应内容按 vuln-000007 敏感信息规则实时匹配，命中写入「系统总览>扫描结果」并在状态栏提示。
               匹配在节点侧的被动流量批量推送环节执行（不在代理热路径上），不影响网页访问速度。 -->
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.realtimeSensitive') }}<TipDot :tip="$t('TaskSettings4Tab.HintRealtimeSensitive')" /></label>
            <label class="modern-switch">
              <input v-model="props.webTaskConf.RealtimeSensitiveMatch" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <!-- 2026-10-29 主机发现端口启用爬虫：打开且本任务附带主机扫描时，把主机扫描发现的
               HTTP/HTTPS 端口作为爬虫额外起点，爬到的数据包自动加入扫描目标。
               归属只要求与勾选 URL 同域名/IP（不要求端口）；「限定扫描范围」写了端口时端口必须一致。
               未勾选主机扫描时本开关不产生任何动作。
               2026-11-03 位置调整：移到「主机扫描」之前（用户指定）。 -->
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.hostPortCrawl') }}<TipDot :tip="$t('TaskSettings4Tab.HintHostPortCrawl')" /></label>
            <label class="modern-switch">
              <input v-model="hostPortCrawl" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <!-- 2026-10-25 主机扫描（混合任务）：勾选后 Web POC 扫描完成自动附带主机扫描
               （ScanCategory=web 且 HostScanConf 带值 = 系统预留的混合任务形态）。
               配置用「主机扫描→模板列表」的默认模板展开；目标保存时从勾选 URL 的主机自动提取。
               未设置默认模板时开关置灰——先在「主机扫描→模板列表」将某个模板设为默认。 -->
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.hostScanAttach') }}<TipDot :tip="hostScanAttachTip" /></label>
            <label class="modern-switch">
              <input v-model="hostScanAttached" type="checkbox" :disabled="!hostScanAttachAvailable">
              <span class="switch-slider"></span>
            </label>
          </div>
          <!-- 勾选后的生效摘要（2026-10-29 精简为一句）：只显示「主机模版：<名称>」。
               原「模版：X（默认模板）· 目标：保存时自动提取勾选 URL 的主机」过长且信息重复——
               目标提取口径已写在开关的 TipDot 里，目标数属于保存后的结果，都不在摘要里展示。 -->
          <div v-if="hostScanAttached" class="form-item">
            <span class="host-template-pill">{{ hostScanAttachSummary }}</span>
          </div>
        </div>
      </div>
    </div>

    <!-- AI 渗透分析设置（2026-08-29 阶段3） -->
    <div class="settings-card">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5z"/></svg>
        <h3 class="card-title">{{ $t('common.aiPentest') }}</h3>
      </div>
      <div class="card-body">
        <div class="form-grid">
          <!-- 2026-09-10 启用POC扫描：关闭后任务不分配到扫描节点，仅执行AI分析（可直接使用AI代码审计/AI渗透） -->
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.enablePocScan') }}<TipDot :tip="$t('TaskSettings4Tab.HintEnablePoc')" /></label>
            <label class="modern-switch">
              <input v-model="pocScanEnabled" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.enableAiPentest') }}<TipDot :tip="$t('TaskSettings4Tab.HintGlobalAiTrigger')" /></label>
            <label class="modern-switch">
              <input v-model="aiEnabled" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('TaskSettings4Tab.EnableCaScan') }}<TipDot :tip="$t('TaskSettings4Tab.HintRulesLocation')" /></label>
            <label class="modern-switch">
              <input v-model="auditEnabled" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
          <!-- 2026-10-25 SCA 组件漏洞扫描：独立开关（与代码审计粗筛平级，默认关闭）。
               解析审计包内依赖清单（go.mod/package-lock.json/pom.xml 等）与漏洞库比对产出依赖漏洞发现；
               只勾 SCA 不勾粗筛时任务走「仅 SCA 扫描」会话。需先上传代码审计包，无包时开关置灰。 -->
          <div class="form-item switch-item">
            <label class="form-label">
              {{ $t('common.enableScaScan') }}<TipDot :tip="scaSwitchTip" />
            </label>
            <label class="modern-switch">
              <input v-model="scaEnabled" type="checkbox" :disabled="!scaSwitchAvailable">
              <span class="switch-slider"></span>
            </label>
          </div>
          <div class="form-item">
            <label class="form-label">{{ $t('common.concurrencyThreads') }}<TipDot :tip="$t('TaskSettings4Tab.HintConcurrency')" /></label>
            <input v-model.number="aiThreads" type="number" min="1" max="10" class="form-input">
          </div>
          <!-- 2026-09-13 重定义：原「优先启用无头浏览器」→「优先使用浏览器操控请求」。
               勾选后 AiAgent 直接拉起有头浏览器，并要求 AI 优先用 browser_* 工具操控请求。 -->
          <div class="form-item switch-item">
            <label class="form-label">{{ $t('common.preferBrowserControl') }}<TipDot :tip="$t('TaskSettings4Tab.HintPreferBrowser')" /></label>
            <label class="modern-switch">
              <input v-model="preferBrowserControl" type="checkbox">
              <span class="switch-slider"></span>
            </label>
          </div>
        </div>
        <div class="audit-package-section">
          <div class="section-sub-header">
            <h4 class="sub-title">{{ $t('common.auditPackage') }}</h4>
            <div class="action-buttons">
              <!-- 只收源码压缩包，不支持 .apk/.war/.jar 等构建产物 -->
              <input ref="auditFileInput" type="file" accept=".zip,.rar,.7z,.tar,.tar.gz,.tgz,.tar.bz2,.tbz2,.gz" multiple style="display:none" @change="onAuditFileSelected">
              <button @click="auditFileInput?.click()" class="btn btn-secondary">{{ $t('common.selectAuditPackage') }}</button>
              <button @click="loadAuditPackages" class="btn btn-secondary">{{ $t('common.refreshList') }}</button>
            </div>
          </div>
          <!-- 暂存区：选择文件只记录路径，保存/保存并开始/添加定时任务成功后自动上传 -->
          <div v-if="pendingAuditFiles.length > 0" class="audit-chip-list">
            <div v-for="(p, i) in pendingAuditFiles" :key="p.file.name + '-' + i" class="audit-file-chip">
              <span class="af-icon" v-html="fileIconSvg(p.file.name)"></span>
              <span class="af-name" :title="p.file.name">{{ p.file.name }}</span>
              <span class="af-size">{{ formatSize(p.file.size) }}</span>
              <span class="af-badge af-badge-gui" :title="$t('TaskSettings4Tab.HintLocalOnly')">{{ $t('common.pendingUpload') }}</span>
              <button class="btn-icon btn-icon-danger" :title="$t('TaskSettings4Tab.Remove')" @click="removePendingAudit(i)">✕</button>
            </div>
            <div class="pending-audit-hint">{{ $t('common.selectedFilesHint', { n: pendingAuditFiles.length }) }}</div>
          </div>
          <!-- 控制器已存审计包：编辑任务回显（来自任务配置 AiSettings.AuditFiles + 控制器实时列表），
               无需重新上传，仅点击删除按钮移除后才需要重新选择上传 -->
          <div v-if="controllerAuditFiles.length > 0" class="audit-chip-list">
            <div v-for="pkg in controllerAuditFiles" :key="pkg.FileHash" class="audit-file-chip">
              <span class="af-icon" v-html="fileIconSvg(pkg.FileName)"></span>
              <div class="af-body">
                <div class="af-line">
                  <span class="af-name" :title="pkg.FileName">{{ pkg.FileName }}</span>
                  <span class="af-size">{{ formatSize(pkg.FileSize) }}</span>
                  <span v-if="pkg.Status && pkg.Status !== 'done'" :class="['af-status', 'af-st-' + pkg.Status]">{{ statusText(pkg.Status) }}</span>
                  <span class="af-badge af-badge-ctl" :title="$t('TaskSettings4Tab.HintUploaded')">{{ $t('common.storedOnController') }}</span>
                </div>
                <div v-if="pkg.RelativePath" class="af-sub" :title="$t('common.storagePathLabel', { path: pkg.RelativePath })">{{ pkg.RelativePath }}</div>
              </div>
              <button class="btn-icon btn-icon-danger" :title="$t('TaskSettings4Tab.HintDeletePackage')" @click="deleteAuditPackage(pkg.FileHash)">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-2 14a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6M14 11v6"/><path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/></svg>
              </button>
            </div>
          </div>
          <div v-if="!props.webTaskConf.TaskIde && pendingAuditFiles.length === 0" class="empty-hint">
            {{ $t('common.auditPackageHint1') }}
          </div>
          <div v-else-if="props.webTaskConf.TaskIde && controllerAuditFiles.length === 0 && pendingAuditFiles.length === 0" class="empty-hint">
            {{ $t('common.auditPackageHint2') }}
          </div>
        </div>
      </div>
    </div>




    <div v-if="showScheduleModal" class="modal-overlay" @click="showScheduleModal = false">
      <div class="modal-container" @click.stop>
        <div class="modal-header">
          <h2 class="modal-title">{{ $t('common.configScheduledTask') }}</h2>
        </div>
        <div class="modal-body compact-theme">
          <div class="settings-section mini">
            <div class="modern-radio-group mini">
              <label v-for="(label, key) in {once:$t('TaskSettings4Tab.CycleOnce'), daily:$t('TaskSettings4Tab.CycleEveryDay'), weekly:$t('TaskSettings4Tab.CycleEveryWeek'), monthly:$t('TaskSettings4Tab.CycleEveryMonth'), interval:$t('TaskSettings4Tab.CycleInterval')}"
                     :key="key" :class="['radio-card', { active: props.webTaskConf.ScheduleTask.Type === key }]">
                <input type="radio" v-model="props.webTaskConf.ScheduleTask.Type" :value="key">
                <span>{{ label }}</span>
              </label>
            </div>
          </div>

          <div class="schedule-config-area">
            <div v-if="['once', 'monthly'].includes(props.webTaskConf.ScheduleTask.Type)" class="settings-group">
              <!-- 一次性任务的有效期语义容易误解（2026-11-02）：执行时间段内没扫完不是"任务作废"，
                   而是暂停并保留进度，有效期内的下个执行时间段继续扫，直到完成一次完整扫描。 -->
              <div class="group-header">
                {{ $t('common.validity') }}
                <TipDot v-if="props.webTaskConf.ScheduleTask.Type === 'once'" :tip="$t('TaskSettings4Tab.HintScheduleValidityOnce')" />
              </div>
              <div class="compact-row">
                <div class="input-unit">
                  <span class="unit-label">{{ $t('common.startDate') }}</span>
                  <ModernDateTimePicker v-model="props.webTaskConf.ScheduleTask.StartDate" mode="date" />
                </div>
                <div class="input-unit">
                  <span class="unit-label">{{ $t('common.endDate') }}</span>
                  <ModernDateTimePicker v-model="props.webTaskConf.ScheduleTask.EndDate" mode="date" :placeholder="props.webTaskConf.ScheduleTask.Type === 'once' ? '' : $t('TaskSettings4Tab.Forever')" />
                </div>
              </div>
              <div v-if="props.webTaskConf.ScheduleTask.Type === 'once'" class="schedule-hint">
                {{ $t('TaskSettings4Tab.ScheduleOnceHint') }}
              </div>
            </div>

            <div v-if="props.webTaskConf.ScheduleTask.Type === 'weekly'" class="settings-group">
              <div class="group-header">{{ $t('common.repeatWeekly') }}</div>
              <div class="week-mini-picker">
                <label v-for="(day, index) in weekdayLabels()" :key="index"
                       :class="['mini-dot', { active: props.webTaskConf.ScheduleTask.Weekdays.includes(index + 1) }]">
                  <input type="checkbox" :value="index + 1" v-model="props.webTaskConf.ScheduleTask.Weekdays">
                  {{ day }}
                </label>
              </div>
            </div>

            <div v-if="props.webTaskConf.ScheduleTask.Type === 'monthly'" class="settings-group">
              <div class="group-header">{{ $t('common.runDate') }}</div>
              <div class="nano-grid">
                <div v-for="d in 31" :key="d"
                     :class="['nano-item', { active: props.webTaskConf.ScheduleTask.MonthDays.includes(d) }]"
                     @click="toggleMonthDay(d)">
                  {{ d }}
                </div>
              </div>
            </div>

            <div class="settings-group no-border">
              <div class="group-header">{{ $t('common.runTimeRange') }}</div>
              <div class="compact-row">
                <div class="input-unit flex-1">
                  <ModernDateTimePicker v-model="props.webTaskConf.ScheduleTask.StartTime" mode="time" />
                </div>
                <span class="to-text">{{ $t('common.to') }}</span>
                <div class="input-unit flex-1">
                  <ModernDateTimePicker v-model="props.webTaskConf.ScheduleTask.EndTime" mode="time" />
                </div>
              </div>
            </div>
<!-- 间隔任务配置 -->
<div v-if="props.webTaskConf.ScheduleTask.Type === 'interval'" class="settings-group">
  <div class="group-header">{{ $t('common.validity') }}</div>
  <div class="compact-row">
    <div class="input-unit">
      <span class="unit-label">{{ $t('common.startDate') }}</span>
      <ModernDateTimePicker v-model="props.webTaskConf.ScheduleTask.StartDate" mode="date" />
    </div>
    <div class="input-unit">
      <span class="unit-label">{{ $t('common.endDate') }}</span>
      <ModernDateTimePicker v-model="props.webTaskConf.ScheduleTask.EndDate" mode="date" :placeholder="$t('TaskSettings4Tab.Forever')" />
    </div>
  </div>
</div>

    <div v-if="props.webTaskConf.ScheduleTask.Type === 'interval'" class="settings-group">
      <div class="group-header">{{ $t('common.interval') }}</div>
      <div class="interval-unit-tabs">
        <label v-for="(label, key) in {days:$t('TaskSettings4Tab.CycleDay'), weeks:$t('TaskSettings4Tab.CycleWeek'), months:$t('TaskSettings4Tab.CycleMonth')}"
              :key="key"
              :class="['interval-tab', { active: props.webTaskConf.ScheduleTask.IntervalUnit === key }]">
          <input type="radio" v-model="props.webTaskConf.ScheduleTask.IntervalUnit" :value="key">
          {{ label }}
        </label>
      </div>
      <div class="interval-value-row">
        <span class="interval-prefix">{{ $t('common.every') }}</span>
        <input
          v-model.number="props.webTaskConf.ScheduleTask.IntervalValue"
          type="number"
          min="1"
          class="tiny-input interval-num-input"
        >
        <span class="interval-suffix">
          {{ {days:$t('TaskSettings4Tab.UnitDay'), weeks:$t('TaskSettings4Tab.UnitWeek'), months:$t('TaskSettings4Tab.UnitMonth')}[props.webTaskConf.ScheduleTask.IntervalUnit] }}执行一次
        </span>
      </div>
    </div>

            <!-- 执行时间段护栏说明（2026-11-02）：窗口到点未扫完 → 系统暂停并保留进度，
                 下个周期/下个执行时间段继续扫剩余目标；人工暂停不在此列，只能手动继续。 -->
            <div class="schedule-hint schedule-resume-hint">
              <TipDot :tip="$t('TaskSettings4Tab.HintScheduleResume')" />
              <span>{{ $t('TaskSettings4Tab.ScheduleResumeHint') }}</span>
            </div>

          </div>
        </div>
        <div class="modal-footer">
          <button @click="createScheduleTask" class="btn btn-primary">{{ $t('common.confirmCreate') }}</button>
          <button @click="showScheduleModal = false" class="btn btn-secondary">{{ $t('common.cancel') }}</button>
        </div>
      </div>
    </div>
  </section>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, type Ref } from 'vue'
import type { WebTaskConf,ScheduleTaskType,HttpTrafficRow,ScanNode,MatchReplacementRule,DomainItem,ScheduleTask,FilterSettings,WebsocketRow,SSERow,TcpMessage,CollectResult,TaskAiSettings,TaskAuditFile } from '@/components/type/WebTaskType'
const { t } = useI18n()

// 星期标签（原为内置中文数组，无法随语言切换）
const weekdayLabels = (): string[] => [
  t('TaskSettings4Tab.Mon'), t('TaskSettings4Tab.Tue'), t('TaskSettings4Tab.Wed'),
  t('TaskSettings4Tab.Thu'), t('TaskSettings4Tab.Fri'), t('TaskSettings4Tab.Sat'),
  t('TaskSettings4Tab.Sun'),
]


import EncodingMenu from "@/components/subcomponent/Setting/EncodingMenu.vue";
import TipDot from "@/components/common/TipDot.vue";
// 统一自绘日期/时间选择器（2026-10-28，3.852）：替代原生 type=date/time，
// 时间固定 24 小时制，不再出现上午/下午选择
import ModernDateTimePicker from "@/components/common/ModernDateTimePicker.vue";
import { eventBus }  from '@/components/js/utils/eventBus';
import { $alert } from "@/components/js/utils/alert";
import tcpBus from '@/components/js/utils/tcpBus'
// 主机扫描模板共享工具（2026-10-25）：默认模板偏好/模板展开/列表拉取解析，与主机扫描面板共用
import {
    readDefaultHostTplId,
    resolveDefaultHostTplId,
    applyHostTemplate,
    loadHostTemplateList,
    parseHostTemplateList,
    HOST_SCAN_DEFAULT_TPL_CHANGED_EVENT,
} from '@/components/js/utils/hostScanTemplate'
import type { HostScanConf, HostScanTemplate } from '@/components/type/WebTaskType'


// ---- 类型定义 ----

/*
interface WebTaskConf {
  ScheduleTask: ScheduleTaskType
  SpecialFlag?: string
  [key: string]: unknown
}*/

// ---- Props & Emits ----
const props = defineProps<{
  webTaskConf: WebTaskConf
}>()

const emit = defineEmits<{
  (e: 'SaveTask'): void
  (e: 'saveAndStartScan'): void
  (e: 'SaveScheduledTask'): void
}>()

// ---- 定时任务 ----
const showScheduleModal: Ref<boolean> = ref(false)

const scheduleTask: Ref<ScheduleTaskType> = ref({
  Type: 'daily',
  StartDate: '',      // 开始日期
  EndDate: '',        // 结束日期
  StartTime: '00:00', // 开始执行时间
  EndTime: '23:59',   // 结束执行时间
  Weekdays: [],       // 周选择 [1,2,3...]
  MonthDays: [],      // 月日期选择 [1,5,10,31...]
})

//更新页面编码设置
function onEncodingChange(newEncoding: string): void {
  // 1. 同步本地状态（其实 v-model 已经做过了，这里可以处理额外逻辑）
  console.log('编码已切换为:', newEncoding);

  // 2. 通过你提到的“数据总线”或者 emit 通知父组件/其他组件
  // 假设你之前提到的 tcpBus 或全局 emit
  //eventBus.emit('update:webTaskScan-encoding', newEncoding);
}

// 处理每月日期的多选切换逻辑
function toggleMonthDay(day: number): void {
  const task = props.webTaskConf.ScheduleTask

  if (!task) return

  if (!task.MonthDays) {
    task.MonthDays = []
  }

  const index = task.MonthDays.indexOf(day)

  if (index > -1) {
    task.MonthDays.splice(index, 1)
  } else {
    task.MonthDays.push(day)
  }
}

//清洗定时任务数据
function normalizeScheduleTask(task: ScheduleTaskType | null | undefined): void {
  if (!task) return

  switch (task.Type) {
    case 'once':
      task.Weekdays = []
      task.MonthDays = []
      break

    case 'daily':
      task.StartDate = ""
      task.EndDate = ""
      task.Weekdays = []
      task.MonthDays = []
      break

    case 'weekly':
      task.StartDate = ""
      task.EndDate = ""
      task.MonthDays = []
      break

    case 'monthly':
      task.Weekdays = []
      break

    case 'interval':
      task.Weekdays = []
      task.MonthDays = []

      if (!task.IntervalUnit) {
        task.IntervalUnit = 'days'
      }

      if (!task.IntervalValue || task.IntervalValue < 1) {
        task.IntervalValue = 1
      }

      break

    default:
      // 防御性处理
      task.Weekdays = []
      task.MonthDays = []
  }
}

async function createScheduleTask(): Promise<void> {
  normalizeScheduleTask(props.webTaskConf.ScheduleTask)

  props.webTaskConf.SpecialFlag = 'check'

  console.log('创建定时任务:', props.webTaskConf.ScheduleTask)

  const confirmed = await $alert.confirm(
      "Save Task",
      t('common.writeRiskWarning'),
      {
        type: 'error',
        confirmText: t('common.ok')
      }
  )

  if (confirmed) {
    emit('SaveScheduledTask')
    showScheduleModal.value = false
  }

}

// ====================== 随机分配扫描节点 / 启用POC扫描（2026-09-10） ======================
// 随机分配扫描节点：选中后保存任务无需选择扫描引擎，扫描时由任意可用节点拉取执行。
// 用 computed 兜底 undefined → 视为选中（与父组件默认值 true / 控制器新建任务默认值一致）。
const randomAssignNode = computed({
  get(): boolean { return (props.webTaskConf as Record<string, unknown>).RandomAssignScanNode === true },
  set(v: boolean) { (props.webTaskConf as Record<string, unknown>).RandomAssignScanNode = v }
})

// 启用POC扫描：控制器镜像字段为 *bool，旧任务 JsonText 缺省（null/undefined）视为选中；
// 关闭后任务不会分配到扫描节点执行 POC 扫描，仅执行 AI 分析（AI代码审计/AI渗透）。
const pocScanEnabled = computed({
  get(): boolean {
    const v = (props.webTaskConf as Record<string, unknown>).EnablePocScan
    return v !== false // null/undefined/true → 选中
  },
  set(v: boolean) { (props.webTaskConf as Record<string, unknown>).EnablePocScan = v }
})

// ====================== 智能调节线程（2026-10-21） ======================
// 默认开启：旧任务 JsonText / 旧控制器回包没有该字段时按开启处理（undefined → true）。
// 开启：扫描节点在目标变慢/连续失败时自动降并发，目标恢复正常后逐步回升到「最大并发数」；
// 关闭：任务始终使用「最大并发数」固定线程，不降级、不挂起。
const smartThreadAdjust = computed({
  get(): boolean { return (props.webTaskConf as Record<string, unknown>).SmartThreadAdjust !== false },
  set(v: boolean) { (props.webTaskConf as Record<string, unknown>).SmartThreadAdjust = v }
})

// ====================== 网站指纹过滤（2026-10-22） ======================
// 空=跟随节点 ScanConfig.yaml（默认 dry-run）；on 才真实跳过 POC。
// 主动探测任务级默认开启；关闭后本任务只使用被动流量做画像。
const fingerprintFilterMode = computed({
  get(): string {
    const v = String((props.webTaskConf as Record<string, unknown>).FingerprintFilterMode || '').toLowerCase()
    return ['off', 'dry-run', 'on'].includes(v) ? v : ''
  },
  set(v: string) { (props.webTaskConf as Record<string, unknown>).FingerprintFilterMode = v }
})
const fingerprintActiveProbe = computed({
  get(): boolean { return (props.webTaskConf as Record<string, unknown>).FingerprintActiveProbe !== false },
  set(v: boolean) { (props.webTaskConf as Record<string, unknown>).FingerprintActiveProbe = v }
})

// ====================== 版本匹配（2026-11-22） ======================
// 默认开启：旧任务 JsonText / 旧控制器回包没有该字段时按开启处理（undefined → true）。
// 开启：站点画像识别的组件版本号（Server 头等公开信息）按本地 CVE 漏洞库受影响版本区间
// 自动匹配，命中生成「版本匹配」标签漏洞；关闭：本任务不进行该匹配，POC 扫描不受影响。
const cveLibMatch = computed({
  get(): boolean { return (props.webTaskConf as Record<string, unknown>).EnableCveLibMatch !== false },
  set(v: boolean) { (props.webTaskConf as Record<string, unknown>).EnableCveLibMatch = v }
})

// ====================== 网站语言（2026-10-24） ======================
// 用户明确知道网站语言时直接指定（节点侧注入画像 ConfirmedLangs，用户断言优先于
// 自动识别）：POC 过滤与目录扫描字典过滤都消费它，跳过不适用的 POC/字典。
// ''=自动识别（默认：被动画像 + 主动探测）；unknown=未知（不过滤）；
// jsp/dotnet 节点侧归一为 java/aspx。
const SITE_LANG_OPTIONS = ['', 'unknown', 'php', 'java', 'jsp', 'aspx', 'asp', 'dotnet', 'go', 'python']
const siteLang = computed({
  get(): string {
    const v = String((props.webTaskConf as Record<string, unknown>).SiteLang || '').toLowerCase()
    return SITE_LANG_OPTIONS.includes(v) ? v : ''
  },
  set(v: string) { (props.webTaskConf as Record<string, unknown>).SiteLang = v }
})

// ====================== 自动化爬虫（2026-09-20） ======================
// 启用自动化爬虫：任务首次下发时由扫描节点按用户勾选的 URL 爬一轮同域链接，
// 爬到的数据包回传控制器落盘并默认加入扫描目标；默认关闭。
const autoCrawl = computed({
  get(): boolean { return (props.webTaskConf as Record<string, unknown>).EnableAutoCrawl === true },
  set(v: boolean) { (props.webTaskConf as Record<string, unknown>).EnableAutoCrawl = v }
})

// 主机发现端口启用爬虫（2026-10-29）：打开且本任务附带主机扫描时，节点把主机扫描
// 端口阶段发现的 HTTP/HTTPS 端点作为爬虫额外起点，爬到的数据包落库后自动加入扫描目标。
// 归属只要求端点与勾选 URL 同域名/IP（不要求端口）；「限定扫描范围」写了端口时端口必须一致。
const hostPortCrawl = computed({
  get(): boolean { return (props.webTaskConf as Record<string, unknown>).HostPortCrawl === true },
  set(v: boolean) { (props.webTaskConf as Record<string, unknown>).HostPortCrawl = v }
})

// 爬虫深度：默认 3 层，范围 1-10（0/空值/越界一律回落 3）
const autoCrawlDepth = computed({
  get(): number {
    const v = Number((props.webTaskConf as Record<string, unknown>).AutoCrawlDepth)
    if (!Number.isFinite(v) || v < 1) return 3
    return Math.min(10, Math.floor(v))
  },
  set(v: number) {
    const n = Math.floor(Number(v))
    ;(props.webTaskConf as Record<string, unknown>).AutoCrawlDepth =
        Number.isFinite(n) && n >= 1 ? Math.min(10, n) : 3
  }
})

// 上次爬取结果的一句话摘要（2026-10-23，编辑任务时回填展示；AutoCrawlAt 为空=还没跑过爬虫）
// 文案走 t() 且在函数内取值，切语言后随 computed 重译。
const autoCrawlStatText = computed<string>(() => {
  const conf = props.webTaskConf as Record<string, unknown>
  const at = String(conf.AutoCrawlAt || '').trim()
  if (!at) return ''
  const visited = Number(conf.AutoCrawlVisited) || 0
  const accepted = Number(conf.AutoCrawlAccepted) || 0
  if (conf.AutoCrawlFailed === true) {
    const reason = String(conf.AutoCrawlReason || '').trim()
    return t('TaskSettings4Tab.AutoCrawlStatFailed', { at, reason: reason || '-' })
  }
  return t('TaskSettings4Tab.AutoCrawlStat', { at, accepted, visited })
})

// ====================== AI 渗透设置（2026-08-29 阶段3） ======================
// 保证 webTaskConf.AiSettings 始终存在（兼容老任务未初始化的情况）
const ensureAiSettings = (): TaskAiSettings => {
  if (!props.webTaskConf.AiSettings) {
    const init: TaskAiSettings = {
      Enabled: true,
      Threads: 2,
      AuditFiles: []
    }
    ;(props.webTaskConf as any).AiSettings = init
  }
  if (!props.webTaskConf.AiSettings.AuditFiles) {
    props.webTaskConf.AiSettings.AuditFiles = []
  }
  if (typeof props.webTaskConf.AiSettings.Threads !== 'number' || props.webTaskConf.AiSettings.Threads < 1) {
    props.webTaskConf.AiSettings.Threads = 2
  }
  // 2026-09-13 根因修复：必须在这里显式补齐 AuditSettings。
  // 此前它只在「启用代码审计粗筛」checkbox 的 getter 里被临时伪造出来（读时补 {Enabled:true}），
  // 界面因此**显示为已勾选**，但任务配置里其实没有这个节点 → 控制器解析到的
  // AuditSettings.Enabled 恒为 false → 审计从不执行且无任何提示（"明明勾了却没跑"）。
  // 这里补齐后，界面显示与控制器读取的是同一份数据，并随任务保存一起持久化。
  const ai = props.webTaskConf.AiSettings as TaskAiSettings
  if (!ai.AuditSettings) {
    ai.AuditSettings = { Enabled: true, RuleIds: [] }
  }
  if (!Array.isArray(ai.AuditSettings.RuleIds)) {
    ai.AuditSettings.RuleIds = []
  }
  // 2026-10-25 SCA 组件漏洞扫描：新建任务显式写 false（默认关闭语义落库）；
  // 老任务编辑时字段缺省（undefined），getter 显示为关，保存后同样显式化。
  if (typeof ai.ScaEnabled !== 'boolean') {
    ai.ScaEnabled = false
  }
  return props.webTaskConf.AiSettings
}

const aiEnabled = computed({
  get(): boolean { return ensureAiSettings().Enabled },
  set(v: boolean) { ensureAiSettings().Enabled = v }
})

const aiThreads = computed({
  get(): number { return ensureAiSettings().Threads },
  set(v: number) {
    const n = Math.max(1, Math.min(10, Number(v) || 2))
    ensureAiSettings().Threads = n
  }
})

// 优先使用浏览器操控请求（任务级，2026-09-13 由「优先启用无头浏览器」重定义）：
// 默认 false=AI 自动渗透以 http_request 为主；勾选=true 时 AiAgent 直接拉起有头浏览器，
// 并要求 AI 优先用 browser_* 工具实际操控浏览器发起请求。全局无头模式仍是总开关。
const preferBrowserControl = computed({
  get(): boolean { return !!ensureAiSettings().PreferBrowserControl },
  set(v: boolean) { ensureAiSettings().PreferBrowserControl = v }
})

// 代码审计粗筛开关（任务级，规则库本身在左侧树「代码审计规则」全局面板维护）
// 2026-09-13：经 ensureAiSettings 读写（不再读时伪造），保证界面状态与持久化配置一致。
const auditEnabled = computed({
  get(): boolean { return ensureAiSettings().AuditSettings!.Enabled },
  set(v: boolean) { ensureAiSettings().AuditSettings!.Enabled = v }
})

// ====================== SCA 组件漏洞扫描（2026-10-25） ======================
// 独立开关（与代码审计粗筛平级，默认关闭）：
//   勾选 → 任务跑 SCA 依赖分析（解析审计包内依赖清单与漏洞库比对产出依赖漏洞发现）；
//   只勾 SCA 不勾粗筛时任务自动走「仅 SCA 扫描」会话，不跑源码规则匹配；
//   取消勾选 → 明确不跑（即使粗筛开着）。
const scaEnabled = computed({
  get(): boolean { return ensureAiSettings().ScaEnabled === true },
  set(v: boolean) { ensureAiSettings().ScaEnabled = v }
})

// ====================== 主机扫描（混合任务，2026-10-25） ======================
// 「扫描配置」卡的主机扫描开关：勾选 = 本任务附带主机扫描（ScanCategory=web 且 HostScanConf
// 带值，节点在 Web POC 扫描完成后自动跑主机扫描）。配置用「主机扫描→模板列表」的默认模板
// 展开（与主机面板共享 localStorage 偏好 hostScanDefaultTplId）；Targets 留空——保存时由
// NewWebTask.vue 从勾选扫描的 URL 行提取主机去重后填入；取消勾选 = 还原纯 Web 任务。

// 模板列表（GetHostScanTemplateList 回包，供默认模板查找与摘要显示）
const hostTplList: Ref<HostScanTemplate[]> = ref([])
// 默认模板 ID（localStorage 偏好；refresh() 时重读，主机面板改了默认后切回本页即生效）
const defaultHostTplId = ref<string>('')

// 默认模板对象（列表里找得到才算；被删除的默认 ID 视同未设置）
const defaultHostTemplate = computed<HostScanTemplate | null>(() => {
  const id = defaultHostTplId.value
  if (!id) return null
  return hostTplList.value.find(tpl => String(tpl.Id) === id) ?? null
})

// 开关可用性：设置了默认模板且模板存在才允许勾选
const hostScanAttachAvailable = computed<boolean>(() => !!defaultHostTemplate.value)

// TipDot 提示：无默认模板说明置灰原因，有则说明开关语义（函数内取 t()，切语言随 computed 重译）
const hostScanAttachTip = computed<string>(() => {
  return hostScanAttachAvailable.value
    ? t('TaskSettings4Tab.HintHostScanAttach')
    : t('TaskSettings4Tab.HintHostScanNoDefaultTpl')
})

// 开关本体：HostScanConf 带值=附带主机扫描（混合任务），undefined=纯 Web（现状）
const hostScanAttached = computed({
  get(): boolean { return !!props.webTaskConf.HostScanConf },
  set(v: boolean) {
    if (v) {
      const tpl = defaultHostTemplate.value
      if (!tpl) return // 置灰路径不该到这里，兜底
      const hs: HostScanConf = {
        Targets: [],
        ExcludeTargets: [],
        TemplateIde: String(tpl.Id),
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
        ServiceDetect: true,
        WebFingerprint: false,
        WeakBrute: false,
        WeakServices: [],
        WeakUserDict: [],
        WeakPassDict: [],
        WeakConcurrency: 20,
        WeakTimeout: 3,
        PortWorkers: 500,
        PortTimeout: 2,
      }
      applyHostTemplate(hs, tpl)
      props.webTaskConf.HostScanConf = hs
    } else {
      props.webTaskConf.HostScanConf = undefined
    }
  }
})

// 摘要（2026-10-29 精简）：只显示一句「主机模版：<模板名>」。
// 目标提取口径在开关的 TipDot 里，目标数是保存后才有意义的结果，都不再放进摘要。
const hostScanAttachSummary = computed<string>(() => {
  const hs = props.webTaskConf.HostScanConf
  const tplName = defaultHostTemplate.value?.Name || hs?.TemplateIde || '-'
  return t('TaskSettings4Tab.HostScanAttachSummary', { name: tplName })
})

// 拉取模板列表并重读默认偏好（挂载与父组件切 tab 的 refresh 都会调用）
const refreshHostTemplates = (): void => {
  defaultHostTplId.value = readDefaultHostTplId()
  loadHostTemplateList()
}

// 审计包列表（从 controller GetCodeAuditPackages 拉取，缓存展示用）
interface AuditPackageRow {
  FileName:  string
  FileSize:  number
  FileHash:  string
  Status:    string
  RelativePath?: string // 控制器存储相对路径（audit/<taskIde>/<hash>/<文件名>）
  Location?:    string // 文件所在位置：controller=已上传控制器
}
const auditPackages: Ref<AuditPackageRow[]> = ref([])
const auditFileInput: Ref<HTMLInputElement | null> = ref(null)

// —— 文件类型图标（按扩展名着色的折角文档 SVG，rar=紫 zip=琥珀 7z=蓝）——
const fileExt = (name: string): string => {
  const m = /\.(zip|rar|7z)$/i.exec(name || '')
  return m ? m[1].toLowerCase() : 'file'
}
const fileIconSvg = (name: string): string => {
  const colors: Record<string, string> = { rar: '#8b5cf6', zip: '#f59e0b', '7z': '#3b82f6', file: '#64748b' }
  const c = colors[fileExt(name)] || colors.file
  // 折角文件纸 + 压缩包拉链纹（线条近似 rar/zip 文件图标语义），颜色随扩展名
  return `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" xmlns="http://www.w3.org/2000/svg">`
    + `<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" fill="${c}26" stroke="${c}" stroke-width="1.6" stroke-linejoin="round"/>`
    + `<polyline points="14 2 14 8 20 8" stroke="${c}" stroke-width="1.6" fill="none" stroke-linejoin="round"/>`
    + `<path d="M8.5 12.5h7M8.5 15.5h7M8.5 18.5h4.5" stroke="${c}" stroke-width="1.3" stroke-linecap="round" opacity="0.75"/>`
    + `</svg>`
}

const formatSize = (bytes: number): string => {
  if (!bytes || bytes <= 0) return '-'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`
  return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`
}

const statusText = (status: string): string => {
  switch (status) {
    case 'done':     return t('TaskSettings4Tab.StatusReady')
    case 'pending':  return t('TaskSettings4Tab.StatusProcessing')
    case 'failed':   return t('TaskSettings4Tab.StatusFailed')
    case 'extracting': return t('TaskSettings4Tab.StatusExtracting')
    default:         return status || '-'
  }
}

// 拉取审计包列表
const loadAuditPackages = (): void => {
  if (!props.webTaskConf.TaskIde) return
  window.api?.TcpSend('MainGui', 'GetCodeAuditPackages', '', '',
    JSON.stringify({ CommandA: 'GetCodeAuditPackages', Data: { TaskIde: props.webTaskConf.TaskIde } }))?.catch(() => {})
}

// 删除审计包
const deleteAuditPackage = async (hash: string): Promise<void> => {
  if (!props.webTaskConf.TaskIde || !hash) return
  const ok = await $alert.confirm(t('TaskSettings4Tab.ConfirmDeleteTitle'), t('TaskSettings4Tab.ConfirmDeletePackage'))
  if (!ok) return
  window.api?.TcpSend('MainGui', 'DeleteCodeAuditPackage', '', '',
    JSON.stringify({ CommandA: 'DeleteCodeAuditPackage', Data: { TaskIde: props.webTaskConf.TaskIde, FileHash: hash } }))?.catch(() => {})
  // 2026-09-09：同步移除任务配置里的审计包元数据（控制器侧也会同步刷新配置）
  if (props.webTaskConf.AiSettings?.AuditFiles) {
    props.webTaskConf.AiSettings.AuditFiles = props.webTaskConf.AiSettings.AuditFiles.filter(f => f.Hash !== hash)
  }
}

// 读取文件为 base64

// ===== 文件选择与上传（暂存 → 保存任务后自动上传，2026-08-30） =====
// 审计对象是源码，仅收源码压缩包；.apk/.war/.jar 是构建产物，不支持
// 与控制器端 common.ArchiveExtract 支持的格式对齐（tar 系列与单文件 gz 同样是纯 Go 解析）
const ALLOWED_AUDIT_EXT = ['.zip', '.rar', '.7z', '.tar.gz', '.tgz', '.tar.bz2', '.tbz2', '.tar', '.gz']
const auditExtAllowed = (name: string): boolean => {
  const lower = name.toLowerCase()
  return ALLOWED_AUDIT_EXT.some(ext => lower.endsWith(ext))
}

// 暂存区：新建任务（TaskIde 为空/未保存）时只记录所选文件，
// 保存/保存并开始/添加定时任务成功后由父组件调用 flushPendingAuditUploads 上传
interface PendingAuditFile { file: File }
const pendingAuditFiles: Ref<PendingAuditFile[]> = ref([])

const removePendingAudit = (idx: number): void => {
  pendingAuditFiles.value.splice(idx, 1)
}

// 文件选择：校验类型/大小后进入暂存区，不立即上传
const onAuditFileSelected = (e: Event): void => {
  const input = e.target as HTMLInputElement
  if (!input.files || input.files.length === 0) return
  for (const file of Array.from(input.files)) {
    if (!auditExtAllowed(file.name)) {
      void $alert.error(t('common.error'), t('TaskSettings4Tab.UnsupportedFileType', { name: file.name }))
      continue
    }
    pendingAuditFiles.value.push({ file })
  }
  // 重置 input 以便下次重复选同名文件
  input.value = ''
}

// 上传暂存文件到指定任务（读取 base64 → UploadCodeAuditPackage）
const uploadPendingAuditFiles = async (ide: string): Promise<void> => {
  const files = pendingAuditFiles.value.slice()
  pendingAuditFiles.value = []
  for (const { file } of files) {
    try {
      // 走流式二进制上传（/tss/v2/blob）：主进程把文件读流直接挂到请求体，不读进内存、不 base64，
      // 因此数 GB 的源码包也能传（旧路径要整包读进内存转 base64，两端各驻留数百 MB）
      const filePath = (file as unknown as { path?: string }).path
      if (!filePath) {
        await $alert.error(t('common.error'), t('TaskSettings4Tab.UploadNoPath', { name: file.name }))
        continue
      }
      const res = await window.api?.uploadAuditPackByPath(ide, file.name, filePath, '')
      if (!res || res.ok !== true) {
        await $alert.error(t('common.error'),
          t('TaskSettings4Tab.UploadFailedReason', { name: file.name, err: (res && res.error) || '' }))
      }
    } catch (err) {
      console.error('读取文件失败', err)
      await $alert.error(t('common.error'), t('TaskSettings4Tab.ReadFileFailed', { name: file.name, err }))
    }
  }
  // 1.5s 后刷新列表（等 controller 异步解压）
  setTimeout(loadAuditPackages, 1500)
}

// 父组件在保存成功（SaveTask-suss）后调用：把暂存文件传给控制器
const flushPendingAuditUploads = (taskIde?: string): void => {
  const ide = taskIde || props.webTaskConf.TaskIde
  if (!ide || pendingAuditFiles.value.length === 0) return
  void uploadPendingAuditFiles(ide)
}

// 订阅 GetCodeAuditPackagesResult / GetCodeAuditPackageDeleted / GetCodeAuditPackageUploaded
// 2026-08-30 修复：tcpBus.broadcast 是全量扇出（频道名只用于退订分组），data 是最后一个参数
// （TCP body 原始 Buffer/Uint8Array），必须用 tcpBus.parseData 解码；订阅退订函数要保存，
// onUnmounted 时注销，避免组件反复挂载泄漏监听器。
let busOffs: Array<() => void> = []
busOffs.push(tcpBus.on('GetCodeAuditPackagesResult', (_c1, c2, _c3, _c4, _s, data: any) => {
  if (c2 !== 'GetCodeAuditPackagesResult' || !data) return
  const parsed = tcpBus.parseData(data)
  if (!parsed) return
  // 2026-09-10 修复：原守卫用 Command4Str（GUI UUID）与 TaskIde 比较——永不相等，
  // 回包全被丢弃，编辑任务时审计包列表恒为空。改为按解析后包装层的 TaskIde 过滤多任务串扰。
  // controller 返回包装 {CommandA, TaskIde, Data:{Total, List:[CodeAuditPackage]}}，
  // CodeAuditPackage 字段 = FileName/FileSize/FileHash/FilePath/Status
  const wrapperTaskIde = parsed?.TaskIde || ''
  if (wrapperTaskIde && props.webTaskConf.TaskIde && wrapperTaskIde !== props.webTaskConf.TaskIde) return
  const inner = parsed?.Data || parsed || {}
  const list = (inner.List || inner.list || inner.Packages || inner.packages || []) as any[]
  auditPackages.value = list.map((p: any) => ({
    FileName: p.FileName || p.Name || '',
    FileSize: p.FileSize || p.Size || 0,
    FileHash: p.FileHash || p.Hash || '',
    Status:   p.Status   || 'done',
    RelativePath: p.FilePath || p.RelativePath || '',
    Location: 'controller',
  }))
}, false))

// 监听上传/删除完成事件（2026-08-29 修正事件名：控制器实际回包 = Upload/DeleteCodeAuditPackageResult）
// 2026-08-30 修复：必须用 c2 过滤，否则任何 TCP 消息都会触发 loadAuditPackages → 请求风暴
// 2026-09-12：解析回包校验 Success——上传失败（超大/格式/控制器异常）此前静默丢弃，
// 用户以为选好了审计包，编辑任务时却什么也没有。失败即弹错误，可见可排查。
const handleAuditChanged = (_c1: string, c2: string, _c3: string, _c4: string, _s: string, data: any): void => {
  if (c2 !== 'UploadCodeAuditPackageResult' && c2 !== 'DeleteCodeAuditPackageResult') return
  if (c2 === 'UploadCodeAuditPackageResult') {
    const parsed = tcpBus.parseData(data)
    const inner = parsed?.Data || parsed || {}
    if (inner && inner.Success === false) {
      void $alert.error(t('common.error'), t('TaskSettings4Tab.UploadFailed', { msg: inner.Message || t('common.unknownError') }))
    }
  }
  loadAuditPackages()
}
busOffs.push(tcpBus.on('UploadCodeAuditPackageResult', handleAuditChanged, false))
busOffs.push(tcpBus.on('DeleteCodeAuditPackageResult', handleAuditChanged, false))
// 主机扫描模板列表回包（2026-10-25，与主机面板同一指令）：供「主机扫描」开关的默认模板查找与摘要
// 2026-10-28 根修：回包是 { CommandA, Data:{ List, Total } }，解析必须取 Data.List（此前取顶层
// List 恒为空 → 默认模板永远找不到、开关恒置灰）。列表到达后统一走 resolveDefaultHostTplId：
// 用户已设默认则用存储值；首装/默认模板已删则自动落 TOP1000 内置模板。
busOffs.push(tcpBus.on('HostScanTemplateList', (_c1, c2, _c3, _c4, _s, data: any) => {
  if (c2 !== 'HostScanTemplateList' || !data) return
  hostTplList.value = parseHostTemplateList(tcpBus.parseData(data))
  defaultHostTplId.value = resolveDefaultHostTplId(hostTplList.value)
}, false))

// 默认模板变更通知（2026-10-28）：主机扫描面板与新建 Web 任务面板都是 v-show 常驻挂载，
// 在主机面板里设/取消默认不会重挂本组件；靠同窗口 eventBus 即时同步，否则用户必须重启 GUI
// 才能让开关可用（用户报障：设了默认模板，开关仍点不开）。
const onDefaultHostTplChanged = (): void => {
  defaultHostTplId.value = readDefaultHostTplId()
  // 列表尚未到达（控制器重启/首帧丢包）时顺手补拉一次
  if (hostTplList.value.length === 0) loadHostTemplateList()
}
eventBus.on(HOST_SCAN_DEFAULT_TPL_CHANGED_EVENT, onDefaultHostTplChanged)

// TCP 恢复连接后补拉（常驻挂载组件的 onMounted 首屏请求可能早于连接建立而丢包）
const offTcpStatus = tcpBus.onStatusChange((st) => {
  if (st?.connected) refreshHostTemplates()
})

// 控制器已存审计包（合并展示，2026-09-10）：
//   1) 任务配置 AiSettings.AuditFiles —— 控制器 syncAuditFilesToTaskConfig 随上传/删除写回，
//      编辑任务装载配置即可立即回显（Location=controller，含 RelativePath），无需重新上传；
//   2) GetCodeAuditPackages 实时列表 —— 切到本 tab 时 refresh() 拉取（含解压状态/精确字节大小）。
// 两来源按 Hash 去重，实时列表优先（数据更新鲜）；删除后配置与列表同步收敛。
const controllerAuditFiles = computed<AuditPackageRow[]>(() => {
  const byHash = new Map<string, AuditPackageRow>()
  for (const f of (props.webTaskConf.AiSettings?.AuditFiles || []) as TaskAuditFile[]) {
    if (!f?.Hash) continue
    byHash.set(f.Hash, {
      FileName: f.Name || '',
      FileSize: (f.SizeMB || 0) * 1024 * 1024,
      FileHash: f.Hash,
      Status:   'done',
      RelativePath: f.RelativePath || '',
      Location: f.Location || 'controller',
    })
  }
  for (const p of auditPackages.value) {
    if (!p.FileHash) continue
    byHash.set(p.FileHash, { ...p, Location: 'controller' })
  }
  return Array.from(byHash.values())
})

// SCA 开关可用性（2026-10-25）：有「控制器已存」或「本地暂存」的审计包才允许勾选。
// 依赖清单在源码包里，没有包 SCA 无从谈起；暂存区选了文件即视为可用
//（保存成功后由父组件 flushPendingAuditUploads 自动上传，控制器触发点无包时兜底跳过并通知）。
const scaSwitchAvailable = computed<boolean>(() => {
  return pendingAuditFiles.value.length > 0 || controllerAuditFiles.value.length > 0
})

// TipDot 提示：无包时说明禁用原因，有包时说明开关语义（函数内取 t()，切语言随 computed 重译）
const scaSwitchTip = computed<string>(() => {
  return scaSwitchAvailable.value
    ? t('TaskSettings4Tab.HintScaScan')
    : t('TaskSettings4Tab.HintScaNoPackage')
})

// 2026-08-30 修复 F12 反复刷屏：
// 1) onMounted 不再自动调 loadAuditPackages（避免切回 tab 时 historyCache 回放触发请求）
// 2) 改为：父组件 NewWebTask 切到 settings4 tab 时主动调 refresh()
// 3) flushPendingAuditUploads：父组件在保存任务成功后调用，自动上传暂存的审计包
// 2026-10-25：refresh 同时刷新主机扫描模板列表与默认模板偏好（开关可用性依赖两者）；
// 2026-10-28 根修：直接把 refresh 接到 refreshHostTemplates（此前的 refresh 只有审计包，
// 与上面注释不符 → 用户设完默认模板切回本页，开关依旧置灰）。
import { onMounted, onUnmounted, watch } from 'vue'
defineExpose({
  refresh: (): void => { loadAuditPackages(); refreshHostTemplates() },
  flushPendingAuditUploads,
})

onMounted(() => {
  refreshHostTemplates()
})
onUnmounted(() => {
  busOffs.forEach(f => f()); busOffs = []
  eventBus.off(HOST_SCAN_DEFAULT_TPL_CHANGED_EVENT, onDefaultHostTplChanged)
  offTcpStatus()
})
</script>

<style src="@/components/css/NewWebTask/TaskSettings4Tab.css" scoped></style>
