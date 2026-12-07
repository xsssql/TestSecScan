<!-- TaskSettings1Tab.vue - 任务设置1面板（代理设置、端口监听、匹配替换、黑白名单） -->
<template>
  <section class="settings-panel">
    <!-- 被动流量代理设置卡片 -->
    <div class="settings-card">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>
        <h3 class="card-title">{{ $t('common.passiveProxyLabel') }}</h3>
      </div>
      <div class="card-body">
        <!-- 被动流量代理 + 安全测试代理，监听时锁定 -->
        <div class="form-group-horizontal" style="margin-top:8px;">
          <label class="form-label">{{ $t('common.passiveProxyLabel') }}<TipDot :tip="$t('TaskSettings1Tab.HintPassiveProxy')" /></label>
          <input v-model="webTaskConf.CaptureDownProxyAddress" type="text" class="form-input-proxy"
                 placeholder="http://127.0.0.1:8080 or socks5://127.0.0.1:8080"
                 :disabled="listenLocked" :class="{ 'input-locked': listenLocked }">
          <label class="form-label" style="margin-left:12px;">{{ $t('common.safeTestProxyLabel') }}<TipDot :tip="$t('TaskSettings1Tab.HintSafeTestProxy')" /></label>
          <input v-model="webTaskConf.SecTestProxyAddress" type="text" class="form-input-proxy"
                 placeholder="http://127.0.0.1:8080 or socks5://127.0.0.1:8080"
                 :disabled="listenLocked" :class="{ 'input-locked': listenLocked }">
        </div>
        <div class="form-group-horizontal" style="margin-top:8px;">
          <label class="form-label">{{ $t('common.whitelistIpLabel') }}<TipDot :tip="$t('TaskSettings1Tab.HintWhitelistIp')" /></label>
          <textarea
              v-model="allowIPsText"
              class="form-textarea form-textarea-fill"
              placeholder="192.168.0.1/24"
              :disabled="listenLocked"
              :class="{ 'input-locked': listenLocked }"
          ></textarea>
        </div>
      </div>
    </div>

    <!-- 端口监听设置卡片 -->
    <div class="settings-card">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>
        <h3 class="card-title">{{ $t('common.passiveListenLabel') }}</h3>
      </div>
      <div class="card-body">
        <!-- 三行共用同一个网格容器：分成三个 grid 时每行第三列的 auto 宽度不同，
             列宽会各行一套，输入框左缘对不齐。 -->
        <div class="listen-grid">
          <!-- 第一行：扫描引擎 | 代理模式 | 启动/停止按钮 -->
          <div class="listen-cell">
            <label class="listen-cell-label" :title="$t('common.scanEngineLabel')"><span class="listen-cell-label-text">{{ $t('common.scanEngineLabel') }}</span></label>
            <div class="listen-ctrl">
              <div class="select-wrapper">
                <select v-model="webTaskConf.SelectedEngine" class="form-select"
                        :disabled="listenLocked" :class="{ 'input-locked': listenLocked }">
                  <!-- 2026-10-20：不再提供“请选择扫描引擎”空项——未选择时由父组件默认选中第一个在线节点 -->
                  <option v-for="ScanNode in webTaskConf.ScanNodeArr" :key="ScanNode.NodeUUID" :value="ScanNode.NodeUUID">
                    {{ ScanNode.NodeName }} ({{ ScanNode.NodeIP }})
                  </option>
                </select>
                <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
              </div>
            </div>
          </div>

          <!-- 代理模式 -->
          <div class="listen-cell">
            <label class="listen-cell-label" :title="$t('common.proxyModeLabel')"><span class="listen-cell-label-text">{{ $t('common.proxyModeLabel') }}</span></label>
            <div class="listen-ctrl">
              <div class="mode-row">
                <div class="select-wrapper">
                  <select v-model="webTaskConf.ProxyMode" class="form-select"
                          :disabled="listenLocked" :class="{ 'input-locked': listenLocked }">
                    <option value="auto">{{ $t('common.auto') }}</option>
                    <option value="local">{{ $t('TaskSettings1Tab.Deploy.Local') }}</option>
                    <option value="direct">{{ $t('TaskSettings1Tab.Deploy.Dmz') }}</option>
                    <option value="shared">{{ $t('TaskSettings1Tab.Deploy.Shared') }}</option>
                  </select>
                  <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
                </div>
                <!-- 气球提示：悬停小图标才显示；内容随模式与所填端口动态变化 -->
                <TipDot :tip="proxyModeTip" />
              </div>
            </div>
          </div>

          <!-- 启动/停止按钮 + 自动安装根证书 -->
          <div class="listen-btn-cell">
            <!-- 2026-10-19：指令在途（listenBusy）时按钮禁用，防止连点导致的启动失败 -->
            <button
                @click="emit('startListening')"
                class="btn"
                :class="isListening ? 'btn-listening-stop' : 'btn-outline-success'"
                :disabled="listenBusy"
            >
              <svg v-if="listenBusy" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" class="cert-spin">
                <path d="M21 12a9 9 0 1 1-6.219-8.56"/>
              </svg>
              <svg v-else-if="isListening" width="14" height="14" viewBox="0 0 24 24" fill="currentColor" stroke="none">
                <rect x="4" y="4" width="16" height="16" rx="2"/>
              </svg>
              <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <polygon points="5 3 19 12 5 21 5 3"/>
              </svg>
              <span class="btn-text" :title="listenBusy
                  ? (isListening ? $t('TaskSettings1Tab.StoppingListen') : $t('TaskSettings1Tab.StartingListen'))
                  : (isListening ? $t('common.stopListen') : ($t('TaskList.Task_Start_Listen') || $t('common.startListen')))">{{ listenBusy
                  ? (isListening ? $t('TaskSettings1Tab.StoppingListen') : $t('TaskSettings1Tab.StartingListen'))
                  : (isListening ? $t('common.stopListen') : ($t('TaskList.Task_Start_Listen') || $t('common.startListen'))) }}</span>
            </button>

            <!-- 自动安装根证书：把 MITM 根证书装进各扫描节点的系统信任库（浏览器能抓包的前提） -->
            <button
                @click="emit('installRootCert')"
                class="btn btn-outline-primary"
                :disabled="installingCert"
                :title="$t('TaskSettings1Tab.InstallRootCertBtn')"
            >
              <svg v-if="installingCert" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" class="cert-spin">
                <path d="M21 12a9 9 0 1 1-6.219-8.56"/>
              </svg>
              <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>
                <path d="M9 12l2 2 4-4"/>
              </svg>
              <span class="btn-text" :title="installingCert ? $t('TaskSettings1Tab.InstallingRootCert') : $t('TaskSettings1Tab.InstallRootCertBtn')">{{ installingCert ? $t('TaskSettings1Tab.InstallingRootCert') : $t('TaskSettings1Tab.InstallRootCertBtn') }}</span>
            </button>
            <!-- 气球提示：说明安装范围 + 「tss / testsecscan」下载入口 -->
            <TipDot :tip="$t('TaskSettings1Tab.HintInstallRootCert')" />
          </div>

          <!-- 第二行：代理用户名、密码 -->
          <div class="listen-cell">
            <label class="listen-cell-label" :title="$t('common.proxyUserLabel')"><span class="listen-cell-label-text">{{ $t('common.proxyUserLabel') }}</span><TipDot :tip="$t('TaskSettings1Tab.HintProxyAuth')" /></label>
            <div class="listen-ctrl">
              <input v-model="webTaskConf.MitmProxyAuthUser" type="text" class="form-input" placeholder=""
                     :disabled="listenLocked" :class="{ 'input-locked': listenLocked }">
            </div>
          </div>
          <div class="listen-cell">
            <label class="listen-cell-label" :title="$t('common.proxyPassLabel')"><span class="listen-cell-label-text">{{ $t('common.proxyPassLabel') }}</span></label>
            <div class="listen-ctrl">
              <input v-model="webTaskConf.MitmProxyAuthPass" type="text" class="form-input" placeholder=""
                     :disabled="listenLocked" :class="{ 'input-locked': listenLocked }">
            </div>
          </div>
          <!-- 状态指示器 -->
          <div class="listen-status-cell">
            <transition name="status-fade">
              <div v-if="listenStatus !== null" class="listen-status-badge" :class="listenStatus ? 'status-success' : 'status-fail'">
                <svg v-if="listenStatus" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="20 6 9 17 4 12"/></svg>
                <svg v-else width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
                <span class="listen-status-text" :title="listenMsg">{{ listenMsg }}</span>
              </div>
            </transition>
          </div>

          <!-- 第三行：扫描节点代理端口 | 控制器代理端口（条件）| 状态指示器 -->
          <div class="listen-cell">
            <label class="listen-cell-label" :title="$t('TaskList.Task_HTTPS_Listen_Port') || $t('common.nodeProxyPortLabel')">
              <span class="listen-cell-label-text">{{ $t('TaskList.Task_HTTPS_Listen_Port') || $t('common.nodeProxyPortLabel') }}</span>
            </label>
            <div class="listen-ctrl">
              <input v-model="webTaskConf.ScanNodeMitmProxyPort" type="text" class="form-input" placeholder="8890"
                     :disabled="listenLocked" :class="{ 'input-locked': listenLocked }">
            </div>
          </div>
          <div class="listen-cell">
            <template v-if="!['auto','local'].includes(webTaskConf.ProxyMode)">
              <label class="listen-cell-label" :title="$t('common.controllerProxyPortLabel')"><span class="listen-cell-label-text">{{ $t('common.controllerProxyPortLabel') }}</span></label>
              <div class="listen-ctrl">
                <input v-model="webTaskConf.ControllerProxyListenPort" type="text" class="form-input" placeholder="8899"
                       :disabled="listenLocked" :class="{ 'input-locked': listenLocked }">
              </div>
            </template>
          </div>
          <!-- 状态指示器（第三列） -->
          <div class="listen-status-cell">
            <transition name="status-fade">
              <div v-if="listenStatus !== null" class="listen-status-badge" :class="listenStatus ? 'status-success' : 'status-fail'">
                <svg v-if="listenStatus" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="20 6 9 17 4 12"/></svg>
                <svg v-else width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
                <span class="listen-status-text">{{ listenStatus ? $t('common.listenOk') : $t('common.listenFailed') }}</span>
              </div>
            </transition>
          </div>
        </div>
      </div>
    </div>

    <!-- ============================================================ -->
    <!-- ===== 匹配替换规则卡片 ===================================== -->
    <!-- ============================================================ -->
    <div class="settings-card">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <polyline points="16 3 21 3 21 8"/><line x1="4" y1="20" x2="21" y2="3"/>
          <polyline points="21 16 21 21 16 21"/><line x1="15" y1="15" x2="21" y2="21"/>
        </svg>
        <h3 class="card-title">{{ $t('common.matchReplaceRules') }}<TipDot :tip="$t('TaskSettings1Tab.HintMatchReplace')" /></h3>
        <!-- 操作按钮 -->
        <div class="action-buttons">
          <button @click="openAddRuleModal" class="btn btn-outline-primary">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
            {{ $t('common.add') }}
          </button>
          <button @click="editSelectedReplaceRule" class="btn btn-outline-secondary">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
            {{ $t('common.editSelected') }}
          </button>
          <button @click="deleteReplaceRule" class="btn btn-outline-danger">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>
            {{ $t('common.deleteSelected') }}
          </button>
          <button @click="clearReplaceRules" class="btn btn-outline-warning">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>
            {{ $t('common.clear') }}
          </button>
        </div>
      </div>
      <div class="card-body">
        <!-- 规则表格 -->
        <div class="table-wrapper">
          <table class="data-table-small">
            <thead>
            <tr>
              <th style="width:40px;">
                <input type="checkbox" @change="selectAllReplaceRules" :checked="isAllRulesSelected" />
              </th>
              <th>{{ $t('common.type') }}</th>
              <th>{{ $t('common.specifiedUrl') }}</th>
              <th>{{ $t('common.matchRule') }}</th>
              <th>{{ $t('common.replaceWith') }}</th>
              <th>{{ $t('common.status') }}</th>
              <th>{{ $t('common.matchMode') }}</th>
              <th style="width:70px;">{{ $t('common.actions') }}</th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="(rule, index) in webTaskConf.DefMatchReplacementRules" :key="rule.MatchRulesIde"
                :class="{ 'row-selected': rule.selected }">
              <td><input type="checkbox" v-model="rule.selected" @click.stop /></td>
              <td>{{ ruleTypeText(rule.Type) }}</td>
              <td>{{ rule.SpecifyUrl || '*' }}</td>
              <td style="max-width:160px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap;" :title="rule.MatchRules">{{ rule.MatchRules }}</td>
              <td style="max-width:160px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap;" :title="rule.ReplaceContent">{{ rule.ReplaceContent }}</td>
              <td>
                <span class="badge badge-clickable" :class="rule.MatchRulesStatus ? 'badge-enabled' : 'badge-disabled'"
                      @click="rule.MatchRulesStatus = !rule.MatchRulesStatus" :title="$t('common.toggleEnableHint')" style="cursor:pointer">
                  {{ rule.MatchRulesStatus ? $t('common.enabled') : $t('common.disabled') }}
                </span>
              </td>
              <td>{{ rule.IsRegex ? $t('common.regex') : $t('common.textReplace') }}</td>
              <td class="action-cell">
                <button class="btn-icon-action btn-edit" @click="openEditRuleModal(index)" :title="$t('common.edit')">
                  <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
                </button>
                <button class="btn-icon-action btn-delete" @click="deleteRuleAt(index)" :title="$t('common.delete')">
                  <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/><path d="M9 6V4h6v2"/></svg>
                </button>
              </td>
            </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- ============================================================ -->
    <!-- ===== 黑白名单域名设置卡片 ================================= -->
    <!-- ============================================================ -->
    <div class="settings-card">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="12" cy="12" r="10"/><line x1="4.93" y1="4.93" x2="19.07" y2="19.07"/>
        </svg>
        <h3 class="card-title">{{ $t('common.domainListLabel') }}<TipDot :tip="$t('TaskSettings1Tab.HintDomainList')" /></h3>
        <!-- 新增域名表单行 -->
        <div class="rule-add-form">
          <label class="form-label">{{ $t('common.domain') }}</label>
          <input v-model="newDomain.BlackWhiteDomain" type="text" class="form-input" placeholder="example.com">
          <label class="form-label">{{ $t('common.remark') }}</label>
          <input v-model="newDomain.BlackWhiteRemarks" type="text" class="form-input" :placeholder="$t('common.remarkPlaceholder')">
          <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
          <label class="toggle-switch toggle-blacklist">
            <input type="checkbox" v-model="newDomain.isBlacklist" />
            <span class="toggle-track"></span>
            <span class="toggle-label">{{ newDomain.isBlacklist ? $t('common.blacklistTag') : $t('common.whitelistTag') }}</span>
          </label>
          <label class="toggle-switch toggle-status">
            <input type="checkbox" v-model="newDomain.isEnabled" />
            <span class="toggle-track"></span>
            <span class="toggle-label">{{ newDomain.isEnabled ? $t('common.enabled') : $t('common.disabled') }}</span>
          </label>
          <button @click="addDomain" class="btn btn-outline-primary">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
            {{ $t('common.addDomain') }}
          </button>
          <button @click="deleteSelectedDomains" class="btn btn-outline-danger" style="margin-left:6px">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>
            {{ $t('common.deleteSelected') }}
          </button>
        </div>
      </div>
      <div class="card-body">
        <!-- 域名表格 -->
        <div class="table-wrapper">
          <table class="data-table-small">
            <thead>
            <tr>
              <th style="width:40px;">
                <input type="checkbox" @change="selectAllDomains" :checked="isAllDomainsSelected" />
              </th>
              <th>#</th>
              <th>{{ $t('common.domain') }}</th>
              <th>{{ $t('common.type') }}</th>
              <th>{{ $t('common.status') }}</th>
              <th>{{ $t('common.remark') }}</th>
              <th style="width:90px;">{{ $t('common.actions') }}</th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="(domain, index) in webTaskConf.DefDomainListBlackWhite" :key="index"
                :class="{ 'row-editing': editingDomainIndex === index, 'row-selected': domain.isEnabled }">
              <td><input type="checkbox" v-model="domain.isEnabled" @click.stop /></td>
              <td>{{ index + 1 }}</td>

              <!-- 编辑态 -->
              <template v-if="editingDomainIndex === index">
                <td><input v-model="domain.BlackWhiteDomain" type="text" class="form-input form-input-sm" style="min-width:120px"></td>
                <td>
                  <div class="select-wrapper select-sm">
                    <select v-model="domain.isBlacklist" class="form-select form-select-sm">
                      <option :value="true">{{ $t('common.blacklistTag') }}</option>
                      <option :value="false">{{ $t('common.whitelistTag') }}</option>
                    </select>
                    <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
                  </div>
                </td>
                <td>
                  <div class="select-wrapper select-sm">
                    <select v-model="domain.isEnabled" class="form-select form-select-sm">
                      <option :value="true">{{ $t('common.enabled') }}</option>
                      <option :value="false">{{ $t('common.disabled') }}</option>
                    </select>
                    <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
                  </div>
                </td>
                <td><input v-model="domain.BlackWhiteRemarks" type="text" class="form-input form-input-sm" style="min-width:100px"></td>
                <td class="action-cell">
                  <button class="btn-icon-action btn-save" @click="confirmEditDomain()" :title="$t('common.save')">
                    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="20 6 9 17 4 12"/></svg>
                  </button>
                  <button class="btn-icon-action btn-cancel-edit" @click="cancelEditDomain()" :title="$t('common.cancel')">
                    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
                  </button>
                </td>
              </template>

              <!-- 非编辑态 -->
              <template v-else>
                <td>{{ domain.BlackWhiteDomain }}</td>
                <td>
                  <span class="badge badge-clickable" :class="domain.isBlacklist ? 'bg-warning' : 'bg-success'"
                        @click="domain.isBlacklist = !domain.isBlacklist" :title="$t('common.toggleListHint')" style="cursor:pointer">
                    {{ domain.isBlacklist ? $t('common.blacklistTag') : $t('common.whitelistTag') }}
                  </span>
                </td>
                <td>
                  <span class="badge badge-clickable" :class="domain.isEnabled !== false ? 'badge-enabled' : 'badge-disabled'"
                        @click="domain.isEnabled = !(domain.isEnabled !== false)" :title="$t('common.toggleEnableHint')" style="cursor:pointer">
                    {{ domain.isEnabled ? $t('common.enabled') : $t('common.disabled') }}
                  </span>
                </td>
                <td>{{ domain.BlackWhiteRemarks }}</td>
                <td class="action-cell">
                  <button class="btn-icon-action btn-edit" @click="startEditDomain(index)" :title="$t('common.edit')">
                    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
                  </button>
                  <button class="btn-icon-action btn-delete" @click="deleteDomainAt(index)" :title="$t('common.delete')">
                    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/><path d="M9 6V4h6v2"/></svg>
                  </button>
                </td>
              </template>
            </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- ============================================================ -->
    <!-- ===== 匹配替换规则 添加/编辑 模态框 ======================== -->
    <!-- ============================================================ -->
    <div v-if="showRuleModal" class="modal-overlay" @click="closeRuleModal">
      <div class="modal-container" @click.stop style="min-width:480px; max-width:560px;">
        <div class="modal-header">
          <h2 class="modal-title">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="16 3 21 3 21 8"/><line x1="4" y1="20" x2="21" y2="3"/>
              <polyline points="21 16 21 21 16 21"/><line x1="15" y1="15" x2="21" y2="21"/>
            </svg>
            {{ ruleModalMode === 'add' ? $t('TaskSettings1Tab.AddRule') : $t('TaskSettings1Tab.EditRule') }}
          </h2>
          <button class="modal-close" @click="closeRuleModal">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          </button>
        </div>
        <div class="modal-body rule-modal-body">
          <!-- 类型 -->
          <div class="rule-modal-field">
            <label class="rule-modal-label">{{ $t('common.type') }}</label>
            <div class="select-wrapper rule-modal-input-full">
              <select v-model="ruleModalForm.Type" class="form-select rule-modal-input-full">
                <option :value="0">{{ $t('common.requestHeaders') }}</option>
                <option :value="1">{{ $t('common.requestBody') }}</option>
                <option :value="2">{{ $t('common.paramName') }}</option>
                <option :value="3">{{ $t('common.paramValue') }}</option>
                <option :value="4">{{ $t('common.responseHeaders') }}</option>
                <option :value="5">{{ $t('common.responseBody') }}</option>
                <option :value="6">{{ $t('common.firstLineRequest') }}</option>
              </select>
              <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
            </div>
          </div>
          <!-- 指定URL -->
          <div class="rule-modal-field">
            <label class="rule-modal-label">{{ $t('common.specifiedUrl') }} <span class="rule-modal-label-hint">{{ $t('common.allUrlHint') }}</span></label>
            <input v-model="ruleModalForm.SpecifyUrl" type="text" class="form-input rule-modal-input-full" :placeholder="$t('common.urlWildcardExample')">
          </div>
          <!-- 匹配规则 -->
          <div class="rule-modal-field">
            <label class="rule-modal-label">{{ $t('common.matchRule') }} <span class="rule-modal-label-hint">{{ $t('common.allContentHint') }}</span></label>
            <textarea v-model="ruleModalForm.MatchRules" class="form-textarea rule-modal-textarea rule-modal-input-full"
                      :placeholder="$t('common.matchRulePlaceholderMultiline')" rows="4"></textarea>
          </div>
          <!-- 替换内容 -->
          <div class="rule-modal-field">
            <label class="rule-modal-label">{{ $t('common.replaceWith') }}</label>
            <textarea v-model="ruleModalForm.ReplaceContent" class="form-textarea rule-modal-textarea rule-modal-input-full"
                      :placeholder="$t('common.replacePlaceholder')" rows="4"></textarea>
          </div>
          <!-- 状态 + 正则 同行 -->
          <div class="rule-modal-bottom-row">
            <div class="rule-modal-bottom-field">
              <label class="rule-modal-label">{{ $t('common.status') }}</label>
              <div class="select-wrapper rule-modal-input-full">
                <select v-model="ruleModalForm.MatchRulesStatus" class="form-select rule-modal-input-full">
                  <option :value="true">{{ $t('common.enabled') }}</option>
                  <option :value="false">{{ $t('common.disabled') }}</option>
                </select>
                <svg class="select-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
              </div>
            </div>
            <div class="rule-modal-bottom-field">
              <label class="rule-modal-label">{{ $t('common.matchMode') }}</label>
              <label class="rule-modal-checkbox-wrap">
                <input type="checkbox" v-model="ruleModalForm.IsRegex">
                <span class="rule-modal-checkbox-box">
                  <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3"><polyline points="20 6 9 17 4 12"/></svg>
                </span>
                <span class="rule-modal-checkbox-text">{{ $t('common.useRegex') }}</span>
              </label>
            </div>
          </div>
        </div>
        <div class="modal-footer">
          <button @click="confirmRuleModal" class="btn btn-outline-success">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>
            {{ ruleModalMode === 'add' ? $t('common.add') : $t('common.save') }}
          </button>
          <button @click="closeRuleModal" class="btn btn-outline-secondary">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
            {{ $t('common.cancel') }}
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, type ComputedRef, type Ref } from 'vue'
import { $alert } from '@/components/js/utils/alert'
import TipDot from '@/components/common/TipDot.vue'
const { t } = useI18n()


// ---- 类型定义 ----
interface MatchReplacementRule {
  selected?: boolean
  MatchRulesIde?: string
  Type: number
  SpecifyUrl: string
  MatchRules: string
  ReplaceContent: string
  MatchRulesStatus: boolean
  IsRegex: boolean
}

interface DomainBlackWhiteItem {
  selected?: boolean
  BlackWhiteDomain: string
  BlackWhiteRemarks: string
  isBlacklist: boolean
  isEnabled: boolean
  BlackWhiteIde?: string
}


interface ScanNode {
  NodeUUID?: string
  NodeName?: string
  [key: string]: unknown
}


interface WebTaskConf {
  // 代理配置
  CaptureDownProxyAddress: string
  SecTestProxyAddress: string

  // 扫描引擎
  SelectedEngine: string
  ScanNodeArr: ScanNode[]

  // 代理模式
  ProxyMode: string

  // 认证
  MitmProxyAuthUser: string
  MitmProxyAuthPass: string

  // 端口
  ScanNodeMitmProxyPort: string
  ControllerProxyListenPort: string

  // 已有字段
  AllowSourceIPs: string[]
  DefMatchReplacementRules: MatchReplacementRule[]
  DefDomainListBlackWhite: DomainBlackWhiteItem[]
}


interface ListenStatusType {
  [key: string]: unknown
}

// ---- Props & Emits ----
const props = defineProps<{
  webTaskConf: WebTaskConf
  isListening: boolean
  listenStatus?: boolean | null
  listenMsg?: string
  // 安装根证书进行中（父组件维护：安装要等所有节点回执，界面上需要"进行中"态）
  installingCert?: boolean
  // 启动/停止监听指令在途（父组件维护，2026-10-19）：按钮禁用 + 配置项锁定，防止连点导致启动失败
  listenBusy?: boolean
}>()

const emit = defineEmits<{
  (e: 'startListening'): void
  // 自动安装根证书：父组件负责发 installMitmRootCert 并处理回执
  (e: 'installRootCert'): void
}>()

// 监听相关输入框的锁定条件（2026-10-19）：正在监听 **或** 启动/停止指令在途。
// 指令在途时也锁：指令里的端口/代理等参数是"点击那一刻"采集的，此时再改会让界面显示与
// 实际生效值不一致（用户以为改了端口，实际监听的是旧端口）。
const listenLocked: ComputedRef<boolean> = computed(
    () => props.isListening === true || props.listenBusy === true
)

// ---- 白名单IP双向绑定 ----
const allowIPsText: ComputedRef<string> = computed({
  get(): string {
    return (props.webTaskConf.AllowSourceIPs || []).join('\n')
  },
  set(val: string): void {
    props.webTaskConf.AllowSourceIPs = [...new Set(
        val.split('\n').map((v: string) => v.trim()).filter((v: string) => v !== '')
    )]
  }
})

// ---- 代理模式气球提示 ----
// 原来在 NewWebTask.vue 里用 $alert 弹窗提示，但 shared（共享管道部署）没有对应文案，
// 于是选它时弹出一个空弹窗。改为随模式变化的内联气球提示（t() 在 computed 内调用，切语言会重译）。
const proxyModeTip: ComputedRef<string> = computed((): string => {
  // 端口取用户当前填写值（空则回落到默认值），因此改端口时提示会实时更新
  const ctl = (props.webTaskConf.ControllerProxyListenPort || '').trim() || '8899'
  const node = (props.webTaskConf.ScanNodeMitmProxyPort || '').trim() || '8891'
  const map: Record<string, string> = {
    auto:   t('NewWebTask.Deploy.Auto', { ctl, node }),
    local:  t('NewWebTask.Deploy.Local', { ctl, node }),
    direct: t('NewWebTask.Deploy.Dmz', { ctl, node }),
    shared: t('NewWebTask.Deploy.Shared', { ctl, node }),
  }
  return map[props.webTaskConf.ProxyMode] || map.auto
})

// ---- 匹配替换规则模态框 ----
const showRuleModal: Ref<boolean>  = ref(false)
const ruleModalMode: Ref<'add' | 'edit'>  = ref('add')   // 'add' | 'edit'
const ruleModalIndex: Ref<number> = ref(-1)
const ruleModalForm: Ref<MatchReplacementRule>  = ref({
  Type: 0,
  SpecifyUrl: '*',
  MatchRules: '',
  ReplaceContent: '',
  MatchRulesStatus: true,
  IsRegex: false
})

// 生成 UUID
function UUID(): string {
  const chars = 'abcdefghijklmnopqrstuvwxyz0123456789'
  const rand  = (n: number): string => Array.from(
      { length: n },
      () => chars[Math.floor(Math.random() * chars.length)]
  ).join('')

  return `${rand(8)}-${rand(4)}-${rand(4)}-${rand(4)}-${rand(12)}`
}

function openAddRuleModal(): void {
  ruleModalMode.value  = 'add'
  ruleModalIndex.value = -1

  ruleModalForm.value  = {
    MatchRulesIde: UUID(),
    Type: 0,
    SpecifyUrl: '*',
    MatchRules: '',
    ReplaceContent: '',
    MatchRulesStatus: true,
    IsRegex: false
  }

  showRuleModal.value  = true
}

function openEditRuleModal(index: number): void {
  ruleModalMode.value  = 'edit'
  ruleModalIndex.value = index

  const r = props.webTaskConf?.DefMatchReplacementRules[index]

  ruleModalForm.value  = {
    MatchRulesIde: r.MatchRulesIde,
    Type: r.Type,
    SpecifyUrl: r.SpecifyUrl ?? '*',
    MatchRules: r.MatchRules ?? '',
    ReplaceContent: r.ReplaceContent ?? '',
    MatchRulesStatus: r.MatchRulesStatus ?? true,
    IsRegex: r.IsRegex ?? false
  }

  showRuleModal.value  = true
}

function confirmRuleModal(): void {
  if (!ruleModalForm.value.MatchRules) {
    $alert.info(t('TaskSettings1Tab.MatchRuleRequired'), t('common.matchRuleRequired'))
    return
  }

  const entry: MatchReplacementRule = {
    selected: false,
    ...ruleModalForm.value
  }

  if (ruleModalMode.value === 'add') {
    props.webTaskConf?.DefMatchReplacementRules.push(entry)
  } else {
    Object.assign(
        props.webTaskConf?.DefMatchReplacementRules[ruleModalIndex.value],
        entry
    )
  }

  showRuleModal.value = false
}

function closeRuleModal(): void {
  showRuleModal.value = false
}

// 类型文本转换
function ruleTypeText(type: number): string {
  const map: Record<number, string> = {
    0: t('common.requestHeaders'),
    1: t('common.requestBody'),
    2: t('common.paramName'),
    3: t('common.paramValue'),
    4: t('common.responseHeaders'),
    5: t('common.responseBody'),
    6: t('common.firstLineRequest')
  }

  return map[type] ?? String(type)
}

// 计算属性：全选状态
const isAllRulesSelected: ComputedRef<boolean> = computed((): boolean => {
  const rules = props.webTaskConf?.DefMatchReplacementRules || []
  return rules.length > 0 && rules.every((r: MatchReplacementRule) => r.selected)
})

const isAllDomainsSelected: ComputedRef<boolean> = computed((): boolean =>
    props.webTaskConf?.DefDomainListBlackWhite?.length > 0 &&
    props.webTaskConf?.DefDomainListBlackWhite?.every((d: DomainBlackWhiteItem) => d.isEnabled)
)

// 规则表格全选/取消全选
function selectAllReplaceRules(event: Event): void {
  const target = event.target as HTMLInputElement

  props.webTaskConf?.DefMatchReplacementRules?.forEach((r: MatchReplacementRule) => {
    r.selected = target.checked
  })
}

// 编辑选中行
function editSelectedReplaceRule(): void {
  const idx = props.webTaskConf?.DefMatchReplacementRules?.findIndex(
      (r: MatchReplacementRule) => r.selected
  )

  if (idx !== -1) {
    openEditRuleModal(idx)
  } else {
    $alert.info(t('common.selectRuleRowToEditFirst'), t('common.selectRuleRowToEditFirst'))
  }
}

// 删除选中行
function deleteReplaceRule(): void {
  const before = props.webTaskConf?.DefMatchReplacementRules?.length

  props.webTaskConf?.DefMatchReplacementRules.splice(
      0,
      props.webTaskConf?.DefMatchReplacementRules?.length,
      ...props.webTaskConf?.DefMatchReplacementRules.filter(
          (r: MatchReplacementRule) => !r.selected
      )
  )

  if (props.webTaskConf?.DefMatchReplacementRules?.length === before) {
    $alert.info(t('common.selectRuleRowFirst'), '')
  }
}

async function deleteRuleAt(index: number): Promise<void> {
  const confirmed = await $alert.confirm(
      t('common.confirmDelete'),
      t('common.confirmDeleteRule'),
      {
        type: 'error',
        confirmText: t('common.deleteNow')
      }
  )

  if (confirmed) {
    props.webTaskConf?.DefMatchReplacementRules.splice(index, 1)
  }
}

async function clearReplaceRules(): Promise<void> {
  const confirmed = await $alert.confirm(
      t('common.confirmClear'),
      t('common.confirmClearAllRules'),
      {
        type: 'error',
        confirmText: t('common.clearNow')
      }
  )

  if (confirmed) {
    props.webTaskConf?.DefMatchReplacementRules?.splice(
        0,
        props.webTaskConf?.DefMatchReplacementRules?.length
    )
  }
}

// ---- 域名管理 ----
const newDomain: Ref<DomainBlackWhiteItem> = ref({
  BlackWhiteDomain: '',
  BlackWhiteRemarks: '',
  isBlacklist: true,
  isEnabled: true,
  selected: false
})

const editingDomainIndex: Ref<number> = ref(-1)

let editingDomainBackup: DomainBlackWhiteItem | null = null

function selectAllDomains(event: Event): void {
  const target = event.target as HTMLInputElement

  props.webTaskConf?.DefDomainListBlackWhite.forEach((d: DomainBlackWhiteItem) => {
    d.isEnabled = target.checked
  })
}

function deleteSelectedDomains(): void {
  const before = props.webTaskConf?.DefDomainListBlackWhite?.length

  props.webTaskConf?.DefDomainListBlackWhite.splice(
      0,
      props.webTaskConf.DefDomainListBlackWhite?.length,
      ...props.webTaskConf?.DefDomainListBlackWhite.filter(
          (d: DomainBlackWhiteItem) => !d.isEnabled
      )
  )

  if (props.webTaskConf?.DefDomainListBlackWhite?.length === before) {
    $alert.info(t('common.selectDomainRowFirst'), '')
  }
}

function addDomain(): void {
  if (!newDomain.value.BlackWhiteDomain) {
    $alert.info(t('common.domainPlaceholder'), '')
    return
  }

  props.webTaskConf?.DefDomainListBlackWhite.push({
    selected: false,
    BlackWhiteDomain: newDomain.value.BlackWhiteDomain,
    BlackWhiteRemarks: newDomain.value.BlackWhiteRemarks,
    isBlacklist: newDomain.value.isBlacklist,
    isEnabled: newDomain.value.isEnabled,
    BlackWhiteIde: String(props.webTaskConf?.DefDomainListBlackWhite?.length + 1)
  })

  newDomain.value = {
    BlackWhiteDomain: '',
    BlackWhiteRemarks: '',
    isBlacklist: true,
    isEnabled: true,
    selected: false
  }
}

function startEditDomain(index: number): void {
  if (editingDomainIndex.value !== -1 && editingDomainIndex.value !== index) {
    cancelEditDomain()
  }

  editingDomainBackup = {
    ...props.webTaskConf?.DefDomainListBlackWhite[index]
  }

  editingDomainIndex.value = index
}

function confirmEditDomain(): void {
  editingDomainIndex.value = -1
  editingDomainBackup = null
}

function cancelEditDomain(): void {
  if (editingDomainIndex.value !== -1 && editingDomainBackup) {
    Object.assign(
        props.webTaskConf?.DefDomainListBlackWhite[editingDomainIndex.value],
        editingDomainBackup
    )
  }

  editingDomainIndex.value = -1
  editingDomainBackup = null
}

async function deleteDomainAt(index: number): Promise<void> {
  const confirmed = await $alert.confirm(
      t('common.confirmDelete'),
      t('common.confirmDeleteDomain'),
      {
        type: 'error',
        confirmText: t('common.deleteNow')
      }
  )

  if (confirmed) {
    props.webTaskConf?.DefDomainListBlackWhite?.splice(index, 1)
  }
}
</script>

<style src="@/components/css/NewWebTask/TaskSettings1Tab.css" scoped></style>
