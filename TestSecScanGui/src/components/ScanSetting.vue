
<template>
  <div class="settings-main-container">
    <!-- 左侧按钮容器 -->
    <div class="settings-sidebar">
      <button
          class="btn  mb-2"
          :class="{ 'btn-primary': othSet.ScanLogActiveTab === 'BasicSettings', 'btn-outline-primary': othSet.ScanLogActiveTab !== 'BasicSettings' }"
          @click="logSelectionFolderSwitching('BasicSettings')">
        {{ $t('ScanSetting.Tab.Basic') }}
      </button>
      <button
          class="btn mb-2"
          :class="{ 'btn-primary': othSet.ScanLogActiveTab === 'OtherSettings', 'btn-outline-primary': othSet.ScanLogActiveTab !== 'OtherSettings' }"
          @click="logSelectionFolderSwitching('OtherSettings')">
        {{ $t('ScanSetting.Tab.Other') }}
      </button>
      <button
          class="btn mb-2"
          :class="{ 'btn-primary': othSet.ScanLogActiveTab === 'NodeConfig', 'btn-outline-primary': othSet.ScanLogActiveTab !== 'NodeConfig' }"
          @click="logSelectionFolderSwitching('NodeConfig')">
        {{ $t('ScanSetting.Tab.Runtime') }}
      </button>
      <button
          class="btn mb-2"
          :class="{ 'btn-primary': othSet.ScanLogActiveTab === 'SpecialSetting', 'btn-outline-primary': othSet.ScanLogActiveTab !== 'SpecialSetting' }"
          @click="logSelectionFolderSwitching('SpecialSetting')">
        {{ $t('ScanSetting.Tab.Special') }}
      </button>
      <!-- API 鉴权（2026-09-30，3.395）：HTTP API 登录用户/权限组/权限树/API Key 集中管理 -->
      <button
          class="btn mb-2"
          :class="{ 'btn-primary': othSet.ScanLogActiveTab === 'ApiAuthSetting', 'btn-outline-primary': othSet.ScanLogActiveTab !== 'ApiAuthSetting' }"
          @click="logSelectionFolderSwitching('ApiAuthSetting')">
        {{ $t('ScanSetting.Tab.ApiAuth') }}
      </button>
      <button
          class="btn mb-2"
          :class="{ 'btn-primary': othSet.ScanLogActiveTab === 'AdvancedSetting', 'btn-outline-primary': othSet.ScanLogActiveTab !== 'AdvancedSetting' }"
          @click="logSelectionFolderSwitching('AdvancedSetting')">
        {{ $t('SoftData.Advanced_Setting') }}
      </button>
      <!-- 软件升级（2026-09-25）：配置项单独一页；检查/下载/应用的动作在「升级」面板（tab 15）里做 -->
      <button
          class="btn mb-2"
          :class="{ 'btn-primary': othSet.ScanLogActiveTab === 'UpdateSetting', 'btn-outline-primary': othSet.ScanLogActiveTab !== 'UpdateSetting' }"
          @click="logSelectionFolderSwitching('UpdateSetting')">
        {{ $t('ScanSetting.Tab.Update') }}
      </button>
    </div>

    <!-- 右侧内容容器 -->
    <div class="settings-content">
      <!-- 常驻操作栏（2026-10-19 用户要求）：保存/撤销配置提到**每个 tab 的最上方**并吸附顶部。
           此前只有「高级设置」页最底部有一对按钮 —— 用户在其他 tab（基础设置/运行配置…）里
           既看不到保存入口，也不确定自己的修改到底存没存。现在：任意 tab 顶部常驻，
           左侧显示"是否有未保存修改"，右侧是撤销/保存。
           注意：本栏保存的是**整份 GUI 配置**（含专项设置与 API 服务配置），与原来底部按钮等价。 -->
      <div class="settings-action-bar">
        <span
            class="settings-action-bar-status"
            :class="hasUnsavedChanges ? 'is-dirty' : 'is-synced'">
          <span class="settings-action-bar-dot"></span>
          {{ hasUnsavedChanges ? $t('ScanSetting.Page.UnsavedChanges') : $t('ScanSetting.Page.ConfigInSync') }}
        </span>
        <span class="settings-action-bar-actions">
          <button class="btn btn-secondary" :disabled="!hasUnsavedChanges" @click="resetNodeConfig">
            {{ $t('ScanSetting.Page.RevertChanges') }}
          </button>
          <button class="btn btn-primary" @click="saveNodeConfig({ includeSpecial: true })">
            {{ $t('common.saveConfig') }}
          </button>
        </span>
      </div>

      <!-- 基础设置页面 -->
      <div v-if="othSet.ScanLogActiveTab === 'BasicSettings'" class="settings-tab-pane">
        <!-- 常规配置 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.General') }}</h6>
          <div class="settings-card-body">
            <!-- 第一行：页面编码、扫描并发量 - 永远并排 -->
            <div class="settings-row-fixed">
              <div class="settings-col-fixed">
                <div class="settings-input-group-inline">
                  <label class="settings-label-fixed">{{ $t('ScanSetting.Page.PageEncoding') }}</label>
                  <EncodingMenu
                      v-model="set.PageEncoding"
                      :options="set.EncodingGroups"
                      @update:modelValue="onEncodingChange"
                  />
                </div>
              </div>
              <div class="settings-col-fixed">
                <div class="settings-input-group-inline">
                  <label class="settings-label-fixed" >{{ $t('ScanSetting.Page.Concurrency') }}</label>
                  <input type="number" class="form-control settings-input-fixed" @change="updateScanConcurrency(($event.target as HTMLInputElement).value)" v-model="set.ScanConcurrency">
                </div>
              </div>
            </div>

            <!-- 第二行：界面字体、数据包字体 - 永远并排 -->
            <div class="settings-row-fixed">
              <div class="settings-col-fixed">
                <div class="settings-input-group-inline">
                  <label class="settings-label-fixed">{{ $t('ScanSetting.Page.UiFont') }}</label>
                  <select class="form-select settings-select-fixed"   @change="updateFont(($event.target as HTMLSelectElement).value)" v-model="set.GuiFont">
                    <option
                        v-for="font in set.SystemFonts"
                        :key="'packet-'+font"
                        :value="font"
                        :style="{ fontFamily: font }"
                    >

                      {{ font }}
                    </option>
                  </select>


                </div>
              </div>
              <div class="settings-col-fixed">
                <div class="settings-input-group-inline">
                  <label class="settings-label-fixed"  >{{ $t('ScanSetting.Page.PacketFont') }}</label>
                  <select
                      class="form-select settings-select-fixed"
                      v-model="set.PacketFont"
                      @change="updatePacketFont(($event.target as HTMLSelectElement).value)"
                  >
                    <option
                        v-for="font in set.SystemFonts"
                        :key="'packet-'+font"
                        :value="font"
                        :style="{ fontFamily: font }"
                    >

                      {{ font }}
                    </option>
                  </select>
                </div>
              </div>
            </div>


          </div>
        </div>

        <!-- 代理配置 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.Proxy') }}</h6>
          <div class="settings-card-body">
            <!-- 全局出口代理（2026-11-01）：原「安全测试代理地址」升级为全局出口代理——
                 所有未指明下游代理的请求（扫描/重放/爆破/资产采集等）默认经它出网；
                 原「抓包下游代理地址」设置项已删除（新建Web任务内的任务级代理设置不受影响） -->
            <div class="settings-input-group mb-3">
              <label class="settings-label">{{ $t('ScanSetting.Page.SafeTestProxy') }}</label>
              <input type="text" class="form-control" :placeholder="$t('ScanSetting.Page.ProxyExample8081')"  v-model="set.SecTestProxyAddress">
            </div>
          </div>
        </div>

        <!-- 跳过扫描配置 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.SkipScanTargets') }}</h6>
          <div class="settings-card-body">
            <div class="settings-textarea-group mb-3">
              <textarea
                  class="form-control settings-textarea"
                  rows="6"
                  :placeholder="$t('ScanSetting.Page.HintDomainListMultiline')"
                  v-model="set.SkipScanDomainIP"></textarea>
              <small class="form-text text-muted">{{ $t('ScanSetting.Page.HintDomainList') }}</small>
            </div>
          </div>
        </div>

        <!-- 自定义协议头 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.DefaultHeaders') }}</h6>
          <div class="settings-card-body">
            <div class="settings-textarea-group">
              <textarea
                  class="form-control settings-textarea"
                  rows="8"
                  :placeholder="$t('ScanSetting.Page.HintHeaderListMultiline')"
                  v-model="set.DefaultCustomProtocolHeader"></textarea>
              <small class="form-text text-muted">{{ $t('ScanSetting.Page.HintHeaderList') }}</small>
            </div>
          </div>
        </div>
      </div>

      <!-- 其他设置页面 -->
      <div v-if="othSet.ScanLogActiveTab === 'OtherSettings'" class="settings-tab-pane">
        <!-- 限定扫描范围 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.ScanScope') }}</h6>
          <div class="settings-card-body">
            <div class="settings-textarea-group mb-3">
              <textarea
                  class="form-control settings-textarea"
                  rows="6"
                  :placeholder="$t('ScanSetting.Page.ScopePlaceholder')"
                  v-model="set.ScanningRange"></textarea>
              <small class="form-text text-muted">{{ $t('ScanSetting.Page.HintScopeList') }}</small>
            </div>
          </div>
        </div>

        <!-- 白名单ip设置 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.Whitelist') }}</h6>
          <div class="settings-card-body">
            <div class="settings-textarea-group mb-3">
              <textarea
                  class="form-control settings-textarea"
                  rows="6"
                  :placeholder="$t('ScanSetting.Page.WhitelistPlaceholder')"
                  v-model="allowIPsText"></textarea>
              <small class="form-text text-muted">{{ $t('ScanSetting.Page.HintIpList') }}</small>
            </div>
          </div>
        </div>

        <!-- Hosts配置 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header settings-card-header--flex">
            <span class="settings-card-header-title">{{ $t('ScanSetting.Page.Hosts') }}</span>
            <HintIcon :text="$t('ScanSetting.Page.HintHostsList')"/>
          </h6>
          <div class="settings-card-body">
            <div class="settings-textarea-group mb-3">
              <textarea
                  class="form-control settings-textarea"
                  rows="6"
                  :placeholder="$t('ScanSetting.Page.HostsPlaceholder')"
                  v-model="set.HostsContent"></textarea>
            </div>
          </div>
        </div>

        <!-- DNS服务器 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.DnsServers') }}</h6>
          <div class="settings-card-body">
            <div class="settings-textarea-group mb-3">
              <textarea
                  class="form-control settings-textarea"
                  rows="6"
                  :placeholder="$t('ScanSetting.Page.DnsPlaceholder')"
                  v-model="set.SetDNS"></textarea>
              <small class="form-text text-muted">{{ $t('ScanSetting.Page.OneIpPerLine') }}</small>
            </div>
          </div>
        </div>
      </div>

      <!-- 节点配置页面 -->
      <div v-if="othSet.ScanLogActiveTab === 'NodeConfig'" class="settings-tab-pane">
        <!-- 运行模式配置 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.RunMode') }}</h6>
          <div class="settings-card-body">
            <div class="settings-input-group mb-3">
              <label class="settings-label">{{ $t('ScanSetting.Page.RunModeLabel') }}</label>
              <div class="form-check form-check-inline">
                <!-- 改动即生效（2026-11-10）：单选不再等「保存配置」，也不提交控制器 ——
                     主进程收到后落盘 config.yaml 并立即启停本机三端 / 换证书 / 重连。 -->
                <input
                    class="form-check-input"
                    type="radio"
                    id="singleMode"
                    value="single"
                    v-model="set.SingleModeConfig.RunMode"
                    :disabled="switchingMode || registering"
                    @change="applyRunModeNow">
                <label class="form-check-label" for="singleMode">{{ $t('ScanSetting.Page.RunModeStandalone') }}</label>
              </div>
              <div class="form-check form-check-inline">
                <input
                    class="form-check-input"
                    type="radio"
                    id="distributedMode"
                    value="distributed"
                    v-model="set.SingleModeConfig.RunMode"
                    :disabled="switchingMode || registering"
                    @change="applyRunModeNow">
                <label class="form-check-label" for="distributedMode">{{ $t('ScanSetting.Page.RunModeDistributed') }}</label>
                <!--
                  气球提示（2026-10-14 用户需求）：编译产物对照 + 两种模式的部署方式说明。
                  用 TipBubble 的 #tip 富文本插槽分行（HintIcon 只支持单段文本，换行会被折叠）；
                  content 保留全文供读屏（aria）与无插槽兜底。
                -->
                <TipBubble
                    class="run-mode-hint"
                    :content="$t('ScanSetting.Page.RunModeHint')"
                    :max-width="460"
                    placement="bottom">
                  <span class="run-mode-hint-icon"><IconBase name="info-circle" :size="14"/></span>
                  <template #tip>
                    <div class="run-mode-hint-text">{{ $t('ScanSetting.Page.RunModeHint') }}</div>
                  </template>
                </TipBubble>
              </div>
            </div>
            <!-- 本机设置说明（2026-11-10）：让用户明确"这一项不依赖控制器、改了就生效" -->
            <small class="form-text text-muted d-block mb-3">{{ $t('ScanSetting.Page.RunModeLocalHint') }}</small>

            <div class="row">
              <div class="col-md-6">
                <div class="settings-input-group mb-3">
                  <label class="settings-label">{{ $t('ScanSetting.Page.ControllerIp') }}</label>
                  <input
                      type="text"
                      class="form-control settings-input-width"
                      v-model="set.SingleModeConfig.ControllerConnectionIP"
                      placeholder="127.0.0.1"
                      @change="saveControllerAddr">
                </div>
              </div>
              <div class="col-md-6">
                <div class="settings-input-group mb-3">
                  <label class="settings-label">{{ $t('ScanSetting.Page.ControllerPort') }}</label>
                  <input
                      type="number"
                      class="form-control settings-input-width"
                      v-model="set.SingleModeConfig.ControllerConnectionPort"
                      placeholder="8812"
                      @change="saveControllerAddr">
                </div>
              </div>
            </div>

            <!-- 分布式注册（2026-11-02）：不需要命令行，填控制器口令后一键注册。
                 2026-11-10：注册 = 切到分布式（换证书 + 停本机三端 + 重连），同一条 IPC。
                 pendingDistributed 时也要显示：用户选了分布式但还没切成功（缺口令/口令错），
                 这个表单就是唯一的补救入口，藏起来就再也切不过去了。 -->
            <div class="row" v-if="set.SingleModeConfig.RunMode === 'distributed' || pendingDistributed">
              <div class="col-md-8">
                <div class="settings-input-group mb-3">
                  <label class="settings-label">
                    {{ $t('ScanSetting.Register.TokenLabel') }}
                    <!-- 口令获取方式较长（含命令行），放进气球提示框；右键可固定后复制 -->
                    <HintIcon :text="$t('ScanSetting.Register.TokenHint')" placement="right"/>
                  </label>
                  <input
                      type="text"
                      class="form-control settings-input-width"
                      v-model="registerToken"
                      :placeholder="$t('ScanSetting.Register.TokenPlaceholder')"
                      autocomplete="off"
                      spellcheck="false">
                </div>
                <!-- 留空也能注册（2026-11-10）：控制器「设置 > 高级设置 > 开放注册」打开
                     「免注册口令注册」后，凭 IP+端口即可。这条说明必须写在这里，
                     否则用户面对一个空白口令框，只会以为"必须去问运维要口令"。 -->
                <small class="form-text text-muted">{{ $t('ScanSetting.Register.PasswordlessTip') }}</small>
              </div>
              <div class="col-md-4">
                <div class="settings-input-group mb-3">
                  <label class="settings-label">&nbsp;</label>
                  <div>
                    <button
                        class="btn btn-primary"
                        :disabled="registering"
                        @click="registerToController"
                    >{{ registering ? $t('ScanSetting.Register.Registering') : $t('ScanSetting.Register.Button') }}</button>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 部署模式（2026-10-19 新增）：互联网部署（默认）/ 内网部署 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.DeployMode') }}</h6>
          <div class="settings-card-body">
            <div class="settings-input-group mb-3">
              <label class="settings-label">{{ $t('ScanSetting.Page.DeployModeLabel') }}</label>
              <div class="form-check form-check-inline">
                <input class="form-check-input" type="radio" id="deployInternet" :value="false" v-model="set.IntranetDeploy">
                <label class="form-check-label" for="deployInternet">{{ $t('ScanSetting.Page.DeployModeInternet') }}</label>
              </div>
              <div class="form-check form-check-inline">
                <input class="form-check-input" type="radio" id="deployIntranet" :value="true" v-model="set.IntranetDeploy">
                <label class="form-check-label" for="deployIntranet">{{ $t('ScanSetting.Page.DeployModeIntranet') }}</label>
                <!--
                  气球提示：说明内网部署到底关掉了什么 + 保存即生效。
                  与运行模式一样用 TipBubble 的 #tip 富文本插槽分行（HintIcon 会折叠换行）。
                -->
                <TipBubble
                    class="run-mode-hint"
                    :content="$t('ScanSetting.Page.DeployModeHint')"
                    :max-width="460"
                    placement="bottom">
                  <span class="run-mode-hint-icon"><IconBase name="info-circle" :size="14"/></span>
                  <template #tip>
                    <div class="run-mode-hint-text">{{ $t('ScanSetting.Page.DeployModeHint') }}</div>
                  </template>
                </TipBubble>
              </div>
            </div>
          </div>
        </div>

        <!-- 系统配置 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.System') }}</h6>
          <div class="settings-card-body">
            <div class="row">
              <div class="col-md-6">
                <div class="settings-input-group mb-3">
                  <label class="settings-label">{{ $t('ScanSetting.Page.DevMode') }}<HintIcon :text="$t('ScanSetting.Page.DevModeHint')" /></label>
                  <div class="form-check form-switch">
                    <input class="form-check-input" type="checkbox"   v-model="set.DeveloperMode"   @change="onDeveloperModeChange">
                  </div>
                </div>
              </div>
              <div class="col-md-6">
                <div class="settings-input-group mb-3">
                  <label class="settings-label">{{ $t('ScanSetting.Page.TrafficCleanup') }}<HintIcon :text="$t('ScanSetting.Page.TrafficCleanupHint')" /></label>
                  <div class="input-group" style="max-width: 150px;">
                    <input type="number" class="form-control" v-model="set.GuiConfig.PassiveSaveMaxDays" min="-1" max="9999999999">
                    <span class="input-group-text">{{ $t('ScanSetting.Page.DaysUnit') }}</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 数据库配置 -->
        <div class="settings-card mb-3">
          <h6 class="settings-card-header">{{ $t('ScanSetting.Page.Database') }}</h6>
          <div class="settings-card-body">
            <div class="settings-input-group mb-3">
              <label class="settings-label">{{ $t('ScanSetting.Page.DbType') }}</label>
              <div class="form-check form-check-inline">
                <input class="form-check-input" type="radio" id="sqliteDB" value="sqlite" v-model="set.GuiConfig.DBConf.DatabaseType">
                <label class="form-check-label" for="sqliteDB">SQLite</label>
              </div>
              <div class="form-check form-check-inline">
                <input class="form-check-input" type="radio" id="mysql" value="mysql" v-model="set.GuiConfig.DBConf.DatabaseType">
                <label class="form-check-label" for="mysql">Mysql</label>
              </div>
              <div class="form-check form-check-inline">
                <input class="form-check-input" type="radio" id="DB" value="postgres" v-model="set.GuiConfig.DBConf.DatabaseType">
                <label class="form-check-label" for="DB">PostSql</label>
              </div>
            </div>

            <!-- SQLite配置 -->
            <div v-if="set.GuiConfig.DBConf.DatabaseType === 'sqlite'" class="database-config-section">
              <div class="alert alert-info" role="alert">
                <IconBase name="info-circle" class="me-2" />
                {{ $t('ScanSetting.Hint.SqliteMode') }}
              </div>
            </div>

            <!-- PostSql、Mysql配置 -->
            <div v-if="set.GuiConfig.DBConf.DatabaseType !== 'sqlite'" class="database-config-section">
              <div class="row">
                <div class="col-md-6">
                  <div class="settings-input-group mb-3">
                    <label class="settings-label">{{ $t('ScanSetting.Page.DbHost') }}</label>
                    <input type="text" class="form-control settings-input-width" v-model="set.GuiConfig.DBConf.Host" placeholder="127.0.0.1">
                  </div>
                </div>
                <div class="col-md-6">
                  <div class="settings-input-group mb-3">
                    <label class="settings-label">{{ $t('ScanSetting.Page.DbPort') }}</label>
                    <input type="number" class="form-control settings-input-width" v-model="set.GuiConfig.DBConf.DatabasePort" placeholder="5432">
                  </div>
                </div>
              </div>

              <div class="row">
                <div class="col-md-6">
                  <div class="settings-input-group mb-3">
                    <label class="settings-label">{{ $t('ScanSetting.Page.DbName') }}</label>
                    <input type="text" class="form-control settings-input-width" v-model="set.GuiConfig.DBConf.DatabaseName" placeholder="TestSecScan">
                  </div>
                </div>
                <div class="col-md-6">
                  <div class="settings-input-group mb-3">
                    <label class="settings-label">{{ $t('common.usernameLabel') }}</label>
                    <input type="text" class="form-control settings-input-width" v-model="set.GuiConfig.DBConf.DatabaseUsername" placeholder="root">
                  </div>
                </div>
              </div>
              <div class="row">
                <div class="col-md-6">
                  <div class="settings-input-group mb-3">
                    <span class="settings-label-group">
                      <label class="settings-label">{{ $t('common.passwordLabel') }}</label>
                      <!-- 气泡提示（2026-09-20 用户要求）：控制器不再把数据库密码回传前端，
                           所以这里天然是空的 —— 必须明确告诉用户"留空 = 沿用已保存的密码"，
                           否则用户会以为密码丢了、或以为必须重填。 -->
                      <HintIcon :text="$t('ScanSetting.Hint.DbPasswordUnchanged')"/>
                    </span>
                    <div class="input-group" style="max-width: 200px;">
                      <!-- 不再提供"眼睛"显隐按钮（用户要求去掉）：密码不回传，框里本就没有明文可看 -->
                      <input type="password" class="form-control" autocomplete="new-password"
                             v-model="set.GuiConfig.DBConf.DatabasePassword"
                             :placeholder="$t('ScanSetting.Page.PasswordPlaceholder')">
                    </div>
                  </div>
                </div>
                <div class="col-md-6">
                  <div class="settings-input-group mb-3">
                    <label class="settings-label">{{ $t('ScanSetting.Page.ExtraArgs') }}</label>
                    <input type="text" class="form-control settings-input-width" v-model="set.GuiConfig.DBConf.Options" :placeholder="$t('ScanSetting.Page.DsnExample')">
                  </div>
                </div>
              </div>

              <div class="col-md-6">
                <div class="settings-input-group mb-3">
                  <label class="settings-label">&nbsp;</label>
                  <button class="btn btn-outline-success" @click="testDatabaseConnection">{{ $t('ScanSetting.Page.TestConnection') }}</button>
                </div>
              </div>
            </div>

            <!-- 连接测试结果 -->
            <div v-if="set.GuiConfig.DbConnectionResult" class="mt-3">
              <div class="alert" :class="set.GuiConfig.DbConnectionResult.Success ? 'alert-success' : 'alert-danger'" role="alert">
                <IconBase :name="set.GuiConfig.DbConnectionResult.Success ? 'check-circle' : 'exclamation-triangle'" class="me-2" />
                {{set.GuiConfig.DbConnectionResult.Message }}
              </div>
            </div>
          </div>
        </div>
      </div>

    <!-- ⚠️ 这里**不能**闭合 .settings-content（2026-10-20 修正）：专项设置、API 设置、升级、高级设置
         四个面板都必须在 .settings-content 之内。历史上这里提前闭合，后四个面板就成了 .settings-content
         的**兄弟节点**（.settings-main-container 的 flex 项）—— 那时 content 是空的、宽度塌成 0，
         恰好看不出来；2026-10-19 把「保存配置/撤销修改」常驻操作栏放进 content 后，操作栏被挤成
         22px 宽（只剩内边距），在专项/API/高级设置三个 tab 里等于"按钮不见了"。 -->

    <!-- 专项设置页面（2026-09-14 新增）：代码审计引擎 + 依赖成分分析（SCA） -->
    <div v-if="othSet.ScanLogActiveTab === 'SpecialSetting'" class="settings-tab-pane">
      <!-- 代码审计引擎 -->
      <div class="settings-card mb-3">
        <h6 class="settings-card-header">{{ $t('ScanSetting.Page.AuditEngine') }}</h6>
        <div class="settings-card-body">
          <!-- 提示图标紧跟标签右侧（2026-09-19 用户反馈）：原来单独占一行，既占版面又不好对应 -->
          <div class="settings-input-group mb-3">
            <span class="settings-label-group">
              <label class="settings-label">{{ $t('ScanSetting.Page.TriageEngine') }}</label>
              <HintIcon :text="$t('ScanSetting.Hint.EngineMode')"/>
            </span>
            <select class="form-select settings-select-fixed" v-model="specialForm.auditRegexFallback">
              <option :value="false">{{ $t('ScanSetting.Page.EngineAst') }}</option>
              <option :value="true">{{ $t('ScanSetting.Page.EngineRegex') }}</option>
            </select>
          </div>
        </div>
      </div>

      <!-- 依赖成分分析（SCA） -->
      <div class="settings-card mb-3">
        <h6 class="settings-card-header">{{ $t('ScanSetting.Page.Sca') }}</h6>
        <div class="settings-card-body">
          <div class="settings-input-group mb-2">
            <label class="settings-label">{{ $t('ScanSetting.Page.ScaEnable') }}</label>
            <div class="form-check m-0">
              <input class="form-check-input" type="checkbox" id="specialAuditScaEnabled"
                     v-model="specialForm.auditScaEnabled">
              <label class="form-check-label" for="specialAuditScaEnabled">{{ $t('ScanSetting.Page.ScaHint') }}</label>
            </div>
          </div>

          <!-- 离线 SCA 组件库开关（2026-10-24）：控制器缓存在线库到 CtlConfig/sca，内网也能做依赖分析 -->
          <div class="settings-input-group mb-2">
            <span class="settings-label-group">
              <label class="settings-label">{{ $t('ScanSetting.Page.ScaOfflineCache') }}</label>
              <HintIcon :text="$t('ScanSetting.Hint.ScaOfflineCache')"/>
            </span>
            <div class="form-check m-0">
              <input class="form-check-input" type="checkbox" id="specialAuditScaOfflineCache"
                     :disabled="!specialForm.auditScaEnabled"
                     v-model="specialForm.auditScaOfflineCache">
              <label class="form-check-label" for="specialAuditScaOfflineCache">{{ $t('ScanSetting.Page.ScaOfflineCacheHint') }}</label>
            </div>
          </div>

          <!-- 离线库状态行（只读展示 + 手动同步入口；打开 tab / 保存后自动刷新）。
               2026-10-25 起同步入口分两个：增量更新（仅扫描沉淀组件，日常用）与
               全量更新（OSV 官方每生态 all.zip 重建全生态库，GB 级下载需确认） -->
          <div class="settings-input-group mb-3 sca-lib-status-row">
            <span class="settings-label-group">
              <label class="settings-label">{{ $t('ScanSetting.Page.ScaLibStatus') }}</label>
              <HintIcon :text="$t('ScanSetting.Hint.ScaLibStatus')"/>
            </span>
            <span class="sca-lib-status-text">{{ scaLibStatusText }}</span>
            <button class="btn btn-sm btn-outline-secondary ms-2" :disabled="scaLibSyncing"
                    @click="refreshScaLibStatus">{{ $t('common.refresh') }}</button>
            <button class="btn btn-sm btn-outline-primary ms-1" :disabled="scaLibSyncing"
                    :title="$t('ScanSetting.Page.ScaLibSyncIncrTip')"
                    @click="triggerScaLibSync('incr')">{{ $t('ScanSetting.Page.ScaLibSyncIncr') }}</button>
            <button class="btn btn-sm btn-outline-warning ms-1" :disabled="scaLibSyncing"
                    :title="$t('ScanSetting.Page.ScaLibSyncFullTip')"
                    @click="triggerScaLibSync('full')">{{ $t('ScanSetting.Page.ScaLibSyncFull') }}</button>
          </div>

          <div class="settings-input-group mb-3">
            <span class="settings-label-group">
              <label class="settings-label">{{ $t('ScanSetting.Page.ScaApiBase') }}</label>
              <HintIcon :text="$t('ScanSetting.Hint.ScaApiBase')"/>
            </span>
            <input type="text" class="form-control" :disabled="!specialForm.auditScaEnabled"
                   :placeholder="$t('ScanSetting.Ph.ScaApiBase', { base: SCA_PUBLIC_API_BASE })"
                   v-model="specialForm.auditScaApiBase">
          </div>

          <div class="settings-row-fixed">
            <div class="settings-col-fixed">
              <div class="settings-input-group-inline">
                <label class="settings-label-fixed">{{ $t('ScanSetting.Page.DbTimeout') }}</label>
                <input type="number" class="form-control settings-input-fixed" min="5" max="600"
                       :disabled="!specialForm.auditScaEnabled" v-model.number="specialForm.auditScaTimeoutSec">
              </div>
            </div>
            <div class="settings-col-fixed">
              <div class="settings-input-group-inline">
                <span class="settings-label-group">
                  <label class="settings-label-fixed">{{ $t('ScanSetting.Page.ScaMaxComponents') }}</label>
                  <HintIcon :text="$t('ScanSetting.Hint.ScaLimits')"/>
                </span>
                <input type="number" class="form-control settings-input-fixed" min="1" max="100000"
                       :disabled="!specialForm.auditScaEnabled" v-model.number="specialForm.auditScaMaxComponents">
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 当前生效（2026-09-20：不再自带保存/重新读取/恢复默认值按钮，随「高级设置 > 保存配置」提交） -->
      <div class="settings-card mb-3">
        <h6 class="settings-card-header settings-card-header--flex">
          <span class="settings-card-header-title">{{ $t('common.currentlyActive') }}</span>
          <span class="settings-card-header-actions">
            <!-- 用户要求：本卡片不再单独放一套「保存配置 / 重新读取 / 恢复默认值」——
                 同一页面两套保存入口容易让人以为"上面保存了、下面没保存"，或漏保存一半。 -->
            <HintIcon :text="$t('ScanSetting.Hint.SpecialSavedByAdvanced')"/>
          </span>
        </h6>
        <div class="settings-card-body">
          <div class="special-status-line"><span class="special-status-key">{{ $t('ScanSetting.Page.AuditEngineLabel') }}</span>{{ engineText(specialForm) }}</div>
          <div class="special-status-line"><span class="special-status-key">{{ $t('ScanSetting.Page.ScaLabel') }}</span>{{ scaText(specialForm) }}</div>
          <div class="special-actions">
            <span v-if="specialLoading" class="text-muted">{{ $t('common.loading') }}</span>
            <span v-else-if="specialSaved" class="text-success">{{ $t('ScanSetting.Page.SavedAndPushed') }}</span>
          </div>
        </div>
      </div>
    </div>

    <!-- 软件升级设置页面（2026-09-25）
         只放**配置**：开关/渠道/服务地址/代理/自动下载安装/校验策略/跳过版本。
         检查、下载、应用与进度展示在 UpdateCenter.vue（左侧树「其他 → 升级」，tab 15）里做——
         升级会退出应用，进度必须常驻在一个不会自己消失的地方（见该组件顶部说明）。 -->
    <!-- API 设置（2026-09-30，3.395/3.397）：v-show 常驻挂载——保存配置时联动本组件 saveSvcConfig -->
    <div v-show="othSet.ScanLogActiveTab === 'ApiAuthSetting'" class="settings-tab-pane">
      <ApiAuthSetting ref="apiAuthSettingRef" />
    </div>
    <div v-if="othSet.ScanLogActiveTab === 'UpdateSetting'" class="settings-tab-pane">
      <UpdateSettings/>
      <!-- 本地组件面板（2026-10-03，B6）：三端释放/守护状态 + 手动重启，与升级设置同页 -->
      <ComponentsPanel/>
    </div>

    <!-- 高级设置页面 -->
    <div v-if="othSet.ScanLogActiveTab === 'AdvancedSetting'" class="settings-tab-pane">
      <!-- 开放注册（2026-09-19）：扩容时打开这个开关，新节点即可注册进来；2 小时后自动关闭。
           注册成功**不弹窗**（避免频繁打扰），新节点直接出现在下面的节点列表里。
           2026-09-19 布局调整（用户反馈）：标题与右侧胶囊曾**挤在同一行互相压字**
           （`.settings-card-header` 是 nowrap + overflow:hidden，而标题当时是裸文本节点、
           不能收缩也不能省略）；现在标题独立成可省略的 flex 项，右侧固定不压缩、带间距。
           同时把「当前状态」从正文提到**标题行**，状态改成胶囊样式。 -->
      <div class="settings-card mb-3">
        <h6 class="settings-card-header settings-card-header--flex">
          <span class="settings-card-header-title">{{ $t('ScanSetting.Enroll.Title') }}</span>
          <span class="settings-card-header-actions">
            <!-- 当前状态胶囊：开放中=橙 / 已关闭=灰 / 未启用 v2=灰 -->
            <span class="status-pill" :class="enrollStatusClass">
              <span class="status-dot"></span>{{ enrollStatusText }}
            </span>
            <HintIcon v-if="enrollStatusHint" :text="enrollStatusHint"/>
            <!-- 传输模式胶囊：一眼看出当前是 v1 / v1+v2 / v2，以及自动升级倒计时 -->
            <HintIcon :text="modePillTitle">
              <span class="mode-pill" :class="modePillClass">
                <span class="mode-dot"></span>{{ modePillText }}
              </span>
            </HintIcon>
          </span>
        </h6>
        <div class="settings-card-body">
          <!-- 开关与口令**同一行**（2026-09-19 用户反馈，改过两版）：
               ① 口令放右侧 col-md-6 → 中间空一大片（用户："太靠右侧了"）；
               ② 改成上下两行 → 用户要求"不要换行显示，需要和允许新节点注册在同一行"。
               现在两者是同一个 flex 行里的项，口令输入框限宽，因此既同行、又不会把开关挤到很远处。
               2026-11-10 在「允许新节点注册」**后面**加了「免注册口令注册」开关（用户要求的位置），
               两个开关是同一个窗口的两种凭据模式（互斥）：开免口令会吊销当前口令。 -->
          <div class="settings-input-group settings-input-group--wrap mb-0">
            <span class="settings-label-group">
              <label class="settings-label">{{ $t('ScanSetting.Enroll.Switch') }}</label>
              <HintIcon :text="$t('ScanSetting.Enroll.Hint')"/>
            </span>
            <div class="form-check form-switch">
              <input class="form-check-input" type="checkbox"
                     :checked="enrollWindow.open && !enrollWindow.passwordless"
                     :disabled="enrollWindow.loading || !enrollWindow.v2Enabled"
                     @change="onToggleEnrollWindow($event)">
            </div>
            <!-- 免注册口令注册（2026-11-10）：打开即开一个 10 分钟的窗口，节点凭 IP+端口注册 -->
            <span class="settings-label-group">
              <label class="settings-label">{{ $t('ScanSetting.Enroll.PasswordlessSwitch') }}</label>
              <HintIcon :text="$t('ScanSetting.Enroll.PasswordlessHint')"/>
            </span>
            <div class="form-check form-switch">
              <input class="form-check-input" type="checkbox"
                     :checked="enrollWindow.open && enrollWindow.passwordless"
                     :disabled="enrollWindow.loading || !enrollWindow.v2Enabled"
                     @change="onTogglePasswordless($event)">
            </div>
            <!-- 口令行：窗口打开（且非免口令模式）就**总是显示**——命令行开窗时 GUI 拿不到明文，
                 但那更要显示（否则用户看到"开放中"却找不到任何口令入口）。 -->
            <template v-if="enrollWindow.open && !enrollWindow.passwordless">
              <span class="settings-label-group settings-label-group--token">
                <label class="settings-label">{{ $t('ScanSetting.Enroll.Token') }}</label>
                <HintIcon :text="$t('ScanSetting.Enroll.TokenHint')"/>
              </span>
              <input type="text" class="form-control form-control-sm enroll-token-input"
                     readonly :value="enrollWindow.secret"
                     :placeholder="$t('ScanSetting.Enroll.TokenOnlyInCli')">
              <button class="btn btn-outline-secondary btn-sm" type="button"
                      :disabled="!enrollWindow.secret"
                      @click="copyText(enrollWindow.secret)">{{ $t('common.copy') }}</button>
              <button class="btn btn-outline-secondary btn-sm" type="button"
                      @click="rotateEnrollToken()">{{ $t('ScanSetting.Enroll.Rotate') }}</button>
            </template>
          </div>
          <!-- 同身份冲突（2026-11-10）：换机器后旧机器还在跑 → 新机器被 409 拒。
               控制器把这次拒绝记下来（5 分钟），这里给一条待确认 + 「允许切换」。
               不自动接管是刻意的：自动踢会让两台持有同一份证书的机器互顶、任务派给随机一台。 -->
          <div v-if="enrollWindow.conflicts.length" class="enroll-conflict">
            <div v-for="c in enrollWindow.conflicts" :key="c.uuid" class="enroll-conflict-item">
              <span class="enroll-conflict-text">
                {{ $t('ScanSetting.Enroll.ConflictDesc', { uuid: c.uuid, old: c.oldAddr, new: c.newAddr }) }}
              </span>
              <button class="btn btn-outline-warning btn-sm" type="button"
                      :disabled="enrollWindow.loading"
                      @click="resolveConflict(c.uuid, true)">{{ $t('ScanSetting.Enroll.ConflictAllow') }}</button>
              <button class="btn btn-outline-secondary btn-sm" type="button"
                      :disabled="enrollWindow.loading"
                      @click="resolveConflict(c.uuid, false)">{{ $t('ScanSetting.Enroll.ConflictIgnore') }}</button>
            </div>
          </div>
        </div>
      </div>

      <!-- 引擎节点管理 -->
      <div class="settings-card mb-3">
        <h6 class="settings-card-header">
          {{ $t('ScanSetting.Section.EngineNodes') }}
        </h6>
        <!-- 卡片区域右键（含空列表）：菜单最上面是「刷新」，向控制器请求重推 GetSetConfig；
             行内右键用 .stop 覆盖为节点菜单（2026-12-22） -->
        <div class="settings-card-body" @contextmenu.prevent="onContextMenu($event, null, 'scan')">
          <div class="table-responsive">
            <table class="table table-sm settings-table engine-table">
              <colgroup>
                <col style="width: 170px">
                <col style="width: 120px">
                <col style="width: 130px">
                <col style="width: 80px">
                <col style="width: 90px">
                <col style="width: 110px">
                <col style="width: 120px">
                <col style="width: 150px">
                <col style="width: 240px">
              </colgroup>
              <thead>
              <tr>
                <th>ID</th>
                <th>{{ $t('common.nodeIp') }}</th>
                <th>{{ $t('common.name') }}</th>
                <th>{{ $t('common.version') }}</th>
                <th>{{ $t('common.status') }}</th>
                <th>{{ $t('common.cpuUsage') }}</th>
                <th>{{ $t('common.memorySize') }}</th>
                <th>{{ $t('common.remark') }}</th>
                <th>{{ $t('common.actions') }}</th>
              </tr>
              </thead>
              <tbody>
              <tr v-for="engine in set.GuiConfig.ScanNodeArr" :key="engine.NodeUUID"  @contextmenu.prevent.stop="onContextMenu($event, engine, 'scan')"
                  :class="{ 'row-active': contextMenu.show && contextMenu.activeNodeId === engine.NodeUUID }">
                <td class="cell-ellipsis" :title="engine.NodeUUID">{{ engine.NodeUUID }}</td>
                <td class="cell-ellipsis cell-copy" :title="$t('common.clickToCopyPrefix') + engine.NodeIP" @click="copyText(engine.NodeIP)">{{ engine.NodeIP }}</td>
                <td>
                  <!-- 编辑节点名称（2026-12-22）：中文输入法下回车/空格用于选词与上屏，
                       只拦截按键冒泡、不触发保存/退出编辑；点击其他地方也不保存，只有「保存」按钮才提交 -->
                  <input v-if="engine.editing" type="text" class="form-control form-control-sm" v-model="engine.NodeName"
                         @keydown="guardEngineEditKey" @keyup="guardEngineEditKey">
                  <span v-else class="cell-ellipsis cell-copy" :title="$t('common.clickToCopyPrefix') + engine.NodeName" @click="copyText(engine.NodeName)">{{ engine.NodeName }}</span>
                </td>
                <td class="cell-ellipsis" :title="engine.Version">{{ engine.Version || '-' }}</td>
                <td>
                    <span class="badge status-badge" :class="getStatusClass(engine.NodeStatus ?? '', engine.Available)">
                      <i :class="getStatusIcon(engine.NodeStatus ?? '', engine.Available)"></i>
                      {{ getStatusText(engine.NodeStatus, engine.Available) }}
                    </span>
                </td>
                <td>
                  <div class="progress" style="height: 15px;">
                    <div class="progress-bar" :style="{width: engine.cpu + '%'}" :class="getCpuClass(engine.NodeCPU ?? 0)">
                      {{ engine.NodeCPU }}%
                    </div>
                  </div>
                </td>
                <td class="cell-ellipsis" :title="engine.NodeMem">{{ engine.NodeMem }}</td>
                <td class="cell-ellipsis" :title="engine.NodeRemarks">{{ engine.NodeRemarks }}</td>
                <td style="white-space: nowrap;">
                  <button v-if="engine.editing" class="btn btn-sm btn-success me-1" @click="saveEngine(engine)">{{ $t('common.save') }}</button>
                  <button v-if="engine.editing" class="btn btn-sm btn-secondary me-1" @click="cancelEdit(engine)">{{ $t('common.cancel') }}</button>
                  <button v-if="!engine.editing" class="btn btn-sm btn-outline-primary me-1" @click="editEngine(engine)">{{ $t('common.edit') }}</button>
                  <button class="btn btn-sm btn-outline-warning me-1" @click="restartEngine(engine)">{{ $t('common.restart') }}</button>
                  <!-- 2026-09-05：删除 = 停用/恢复（状态在线↔不可用切换），不再移除节点 -->
                  <button
                    class="btn btn-sm me-1"
                    :class="engine.Available === false ? 'btn-outline-success' : 'btn-outline-danger'"
                    @click="toggleEngineAvailable(engine, 'scan')"
                  >{{ engine.Available === false ? $t('common.restore') : $t('common.deactivate') }}</button>
                </td>
              </tr>
              <tr v-if="!set.GuiConfig.ScanNodeArr || set.GuiConfig.ScanNodeArr.length === 0">
                <td colspan="9" class="text-center text-muted" style="padding:14px">
                  {{ $t('ScanSetting.Empty.NoOnlineScanNode') }}
                </td>
              </tr>
              </tbody>
            </table>
          </div>

          <!-- AI 引擎节点（AiAgent）列表：数据随 GetSetConfig 的 GuiConfig.AiAgentArr 同步（Source=3，含心跳负载） -->
          <div class="d-flex justify-content-between align-items-center mt-3 mb-2">
            <span class="settings-label">{{ $t('ScanSetting.Page.AiEngineNode') }}</span>
            <span class="text-muted" style="font-size:12px">{{ $t('ScanSetting.Page.AiEngineNodeHint') }}</span>
          </div>
          <div class="table-responsive">
            <table class="table table-sm settings-table engine-table">
              <colgroup>
                <col style="width: 170px">
                <col style="width: 120px">
                <col style="width: 140px">
                <col style="width: 80px">
                <col style="width: 90px">
                <col style="width: 90px">
                <col style="width: 90px">
                <col style="width: 130px">
                <col style="width: 90px">
                <col style="width: 190px">
              </colgroup>
              <thead>
              <tr>
                <th>ID</th>
                <th>{{ $t('common.nodeIp') }}</th>
                <th>{{ $t('common.name') }}</th>
                <th>{{ $t('common.version') }}</th>
                <th>{{ $t('common.status') }}</th>
                <th>{{ $t('common.cpuLoad') }}</th>
                <th>{{ $t('common.memoryUsage') }}</th>
                <th>{{ $t('ScanSetting.Page.RunningTotalTasks') }}</th>
                <th>{{ $t('common.maxConcurrency') }}</th>
                <th>{{ $t('common.actions') }}</th>
              </tr>
              </thead>
              <tbody>
              <tr v-for="agent in set.GuiConfig.AiAgentArr" :key="agent.NodeUUID"
                  @contextmenu.prevent.stop="onContextMenu($event, agent, 'ai')"
                  :class="{ 'row-active': contextMenu.show && contextMenu.activeNodeId === agent.NodeUUID }">
                <td class="cell-ellipsis" :title="agent.NodeUUID">{{ agent.NodeUUID }}</td>
                <td class="cell-ellipsis cell-copy" :title="$t('common.clickToCopyPrefix') + agent.NodeIP" @click="copyText(agent.NodeIP)">{{ agent.NodeIP }}</td>
                <td class="cell-ellipsis cell-copy" :title="$t('common.clickToCopyPrefix') + agent.NodeName" @click="copyText(agent.NodeName)">{{ agent.NodeName }}</td>
                <td class="cell-ellipsis" :title="agent.Version">{{ agent.Version || '-' }}</td>
                <td>
                  <span class="badge status-badge" :class="getStatusClass(agent.NodeStatus ?? '', agent.Available)">
                    <i :class="getStatusIcon(agent.NodeStatus ?? '', agent.Available)"></i>
                    {{ getStatusText(agent.NodeStatus, agent.Available) }}
                  </span>
                </td>
                <td class="cell-ellipsis" :title="(agent.CpusPercent ?? 0).toFixed(1) + '%'">{{ (agent.CpusPercent ?? 0).toFixed(1) }}%</td>
                <td class="cell-ellipsis" :title="(agent.MemPercent ?? 0).toFixed(1) + '%'">{{ (agent.MemPercent ?? 0).toFixed(1) }}%</td>
                <td class="cell-ellipsis" :title="`${agent.RunningTasks ?? 0} / ${agent.TotalTasks ?? 0}`">{{ agent.RunningTasks ?? 0 }} / {{ agent.TotalTasks ?? 0 }}</td>
                <td class="cell-ellipsis" :title="String(agent.MaxConcurrency ?? 2)">{{ agent.MaxConcurrency ?? 2 }}</td>
                <td style="white-space: nowrap;">
                  <button class="btn btn-sm btn-outline-warning me-1" @click="restartAgent(agent)">{{ $t('common.restart') }}</button>
                  <button
                    class="btn btn-sm"
                    :class="agent.Available === false ? 'btn-outline-success' : 'btn-outline-danger'"
                    @click="toggleEngineAvailable(agent, 'ai')"
                  >{{ agent.Available === false ? $t('common.restore') : $t('common.deactivate') }}</button>
                </td>
              </tr>
              <tr v-if="!set.GuiConfig.AiAgentArr || set.GuiConfig.AiAgentArr.length === 0">
                <td colspan="9" class="text-center text-muted" style="padding:14px">
                  {{ $t('ScanSetting.Empty.NoOnlineAiAgent') }}
                </td>
              </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <!-- 常用功能 -->
      <div class="settings-card mb-3">
        <h6 class="settings-card-header">{{ $t('ScanSetting.Page.CommonFeatures') }}</h6>
        <div class="settings-card-body">
          <div class="row mb-3">
            <div class="col-md-3">
              <label class="settings-label">{{ $t('ScanSetting.Page.SelectNode') }}</label>
              <select class="form-select" v-model="othSet.SelectedEngineId">
                <option value="">{{ $t('ScanSetting.Page.SelectEngineNodePlaceholder') }}</option>
                <optgroup :label="$t('ScanSetting.Page.ScanNode')">
                  <option v-for="engine in set.GuiConfig.ScanNodeArr" :key="engine.NodeUUID" :value="engine.NodeUUID">
                    {{ engine.NodeName }} ({{ engine.NodeIP }})
                  </option>
                </optgroup>
                <optgroup :label="$t('ScanSetting.Page.AiEngineNode')">
                  <option v-for="agent in set.GuiConfig.AiAgentArr" :key="agent.NodeUUID" :value="agent.NodeUUID">
                    {{ agent.NodeName }} ({{ agent.NodeIP }})
                  </option>
                </optgroup>
              </select>
            </div>
            <div class="col-md-3">
              <label class="settings-label">{{ $t('ScanSetting.Page.FunctionType') }}</label>
              <select class="form-select" v-model="othSet.SelectedFunction">
                <option value="">{{ $t('ScanSetting.Page.SelectFunction') }}</option>
                <option value="ping">Ping</option>
                <option value="telnet">Telnet</option>
                <option value="udp">{{ $t('ScanSetting.Page.FuncUdpScan') }}</option>
                <option value="portscan">{{ $t('ScanSetting.Page.FuncTcpScan') }}</option>
                <option value="nmap">Nmap</option>
                <option value="curl">Curl</option>
                <option value="nslookup">nslookup</option>
                <option value="traceroute">tracert(traceroute)</option>
                <option value="route">route</option>
                <option value="netstat">netstat(ss)</option>
              </select>
            </div>
            <div class="col-md-4">
              <label class="settings-label">{{ $t('ScanSetting.Page.CommandArgs') }}</label>
              <input type="text" class="form-control" v-model="othSet.FunctionCommand"
                     :placeholder="getFunctionPlaceholder()"
                     :disabled="!othSet.SelectedFunction">
            </div>
            <div class="col-md-2">
              <label class="settings-label">&nbsp;</label>
              <div class="d-flex flex-column gap-2">
                <button class="btn btn-primary w-100" @click="executeFunction"
                        :disabled="!othSet.SelectedEngineId || !othSet.SelectedFunction">{{ $t('common.execute') }}</button>
                <button class="btn btn-outline-secondary w-100" @click="writeTestResult"
                        :title="$t('ScanSetting.Page.ShowLinkTestHint')">{{ $t('ScanSetting.Page.TestWrite') }}</button>
              </div>
            </div>
          </div>
          <!-- 执行结果显示 -->
          <div v-if="othSet.FunctionResult" class="execution-result">
            <div
                class="execution-result-header"
                @click="othSet.resultCollapsed = !othSet.resultCollapsed"
            >
              <span class="execution-result-title">
                <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/>
                </svg>
                {{ $t('ScanSetting.Field.ExecResult') }}
              </span>
              <span
                  class="execution-result-arrow"
                  :class="{ 'is-open': !othSet.resultCollapsed }"
              >
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                <polyline points="6 9 12 15 18 9"/>
              </svg>
            </span>
            </div>

            <div v-show="!othSet.resultCollapsed" class="execution-result-body">
              <pre class="result-pre">{{ othSet.FunctionResult }}</pre>
            </div>
          </div>

          <!-- 外部工具环境（按节点配置，随顶部「保存配置」一起提交下发）
               2026-10-19 用户反馈两处问题，这里改了：
               ① "不会自动获取" —— 扫描节点注册时已上报本机**自动探测**到的 java/python 目录
                  （ScanNodeArr.JavaPathDetected/PythonPathDetected），现在显示在输入框下方，
                  并给「使用探测值」一键填入（不做自动填值：一填就随保存固化成显式配置，
                  将来 java/python 换版本目录反而失效）；
               ② "保存后马上变空" —— 控制器回显链路修复后，显式配置（JavaPath/PythonPath）
                  会被回填，不再被下发的空值刷掉（见控制器 service.scanNodeForGui）。 -->
          <div class="row mb-3">
            <div class="col-12">
              <hr>
              <label class="settings-label fw-bold">{{ $t('ScanSetting.Page.ExternalToolsEnv') }}</label>
              <div class="text-muted small mb-2">
                {{ $t('ScanSetting.Hint.NodeRuntimePath') }}

              </div>
            </div>
            <div v-if="selectedEngine" class="col-md-5">
              <label class="settings-label">{{ $t('ScanSetting.Page.JavaPathLabel') }}</label>
              <div class="settings-path-row">
                <input type="text" class="form-control" v-model="selectedEngine.JavaPath"
                       :placeholder="selectedEngine.JavaPathDetected || $t('ScanSetting.Page.JavaPathExample')">
                <button type="button" class="btn btn-sm btn-outline-secondary settings-path-use"
                        :disabled="!selectedEngine.JavaPathDetected || selectedEngine.JavaPath === selectedEngine.JavaPathDetected"
                        @click="useDetectedPath('java')">
                  {{ $t('ScanSetting.Page.UseDetected') }}
                </button>
              </div>
              <small class="form-text text-muted">{{ detectedPathText('java') }}</small>
            </div>
            <div v-if="selectedEngine" class="col-md-5">
              <label class="settings-label">{{ $t('ScanSetting.Page.PythonPathLabel') }}</label>
              <div class="settings-path-row">
                <input type="text" class="form-control" v-model="selectedEngine.PythonPath"
                       :placeholder="selectedEngine.PythonPathDetected || $t('ScanSetting.Page.PythonPathExample')">
                <button type="button" class="btn btn-sm btn-outline-secondary settings-path-use"
                        :disabled="!selectedEngine.PythonPathDetected || selectedEngine.PythonPath === selectedEngine.PythonPathDetected"
                        @click="useDetectedPath('python')">
                  {{ $t('ScanSetting.Page.UseDetected') }}
                </button>
              </div>
              <small class="form-text text-muted">{{ detectedPathText('python') }}</small>
            </div>
            <div v-if="!selectedEngine" class="col-md-10 text-muted">
              {{ isSelectedAiAgent
                  ? $t('ScanSetting.Page.AiEngineNodeToolHint')
                  : $t('ScanSetting.Page.SelectScanNodeFirst') }}
            </div>
          </div>

        </div>
      </div>

      <!-- 匹配和替换规则 -->
      <div class="settings-card mb-3">
        <h6 class="settings-card-header settings-card-header--flex">
          <span class="settings-card-header-title">{{ $t('ScanSetting.Label.DefaultReplaceRules') }}</span>
          <span class="settings-card-header-actions">
            <button class="btn btn-sm btn-primary" @click="openAddRuleModal">{{ $t('ScanSetting.Page.AddRule') }}</button>
          </span>
        </h6>
        <div class="settings-card-body">
          <div class="table-responsive">
            <table class="table table-sm settings-table">
              <thead>
              <tr>
                <th style="width:40px;">
                  <input type="checkbox" @change="selectAllReplaceRules" />
                </th>
                <th>{{ $t('common.type') }}</th>
                <th>{{ $t('common.specifiedUrl') }}</th>
                <th>{{ $t('ScanSetting.Page.MatchRule') }}</th>
                <th>{{ $t('ScanSetting.Page.ReplaceWith') }}</th>
                <th>{{ $t('common.status') }}</th>
                <th>{{ $t('ScanSetting.Page.MatchMode') }}</th>
                <th>{{ $t('common.actions') }}</th>
              </tr>
              </thead>
              <tbody>
              <tr v-for="rule in set.DefMatchReplacementRules" :key="rule.MatchRulesIde">
                <td>
                  <div class="form-check justify-content-center">
                    <input type="checkbox" class="form-check-input m-0" v-model="rule.checked" />
                  </div>
                </td>
                <td>{{ typeText(rule.Type) }}</td>
                <td style="max-width:120px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap;"
                    :title="rule.SpecifyUrl">{{ rule.SpecifyUrl || '*' }}</td>
                <td style="max-width:160px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap;"
                    :title="rule.MatchRules">{{ rule.MatchRules }}</td>
                <td style="max-width:160px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap;"
                    :title="rule.ReplaceContent">{{ rule.ReplaceContent }}</td>
                <td>
            <span class="badge"
                  :class="rule.MatchRulesStatus ? 'bg-success' : 'bg-secondary'"
                  style="cursor:pointer"
                  @click="rule.MatchRulesStatus = !rule.MatchRulesStatus"
                  :title="$t('common.clickToToggle')">
              {{ rule.MatchRulesStatus ? $t('common.enabled') : $t('common.disabled') }}
            </span>
                </td>
                <td>{{ rule.IsRegex ? $t('ScanSetting.Page.Regex') : $t('ScanSetting.Page.TextReplace') }}</td>
                <td>
                  <button class="btn btn-sm btn-outline-primary me-1"
                          @click="openEditRuleModal(rule)">{{ $t('common.edit') }}</button>
                  <button class="btn btn-sm btn-outline-danger"
                          @click="deleteRule(rule.MatchRulesIde)">{{ $t('common.delete') }}</button>
                </td>
              </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <!-- 白/黑名单域名 -->
      <div class="settings-card mb-3">
        <h6 class="settings-card-header settings-card-header--flex">
          <span class="settings-card-header-title">{{ $t('ScanSetting.Page.DefaultDomainList') }}</span>
          <div class="rule-add-form d-flex align-items-center gap-2 settings-card-header-actions">
            <input type="text" class="form-control form-control-sm" style="width: 150px;" v-model="set.newDomain.BlackWhiteDomain" :placeholder="$t('common.domain')">
            <label class="checkbox-label-inline">
              <input type="checkbox" v-model="set.newDomain.isBlacklist"> {{ $t('common.blacklist') }}
            </label>

            <input type="text" class="form-control form-control-sm" style="width: 150px;" v-model="set.newDomain.BlackWhiteRemarks" :placeholder="$t('common.remark')">
            <button class="btn btn-sm btn-primary" @click="addDomain">{{ $t('ScanSetting.Page.AddDomain') }}</button>
          </div>

        </h6>
        <div class="settings-card-body">
          <div class="table-responsive defdomain-table-scroll">
            <table class="table table-sm settings-table">
              <thead>
              <tr>
                <th style="width: 60px;">
                  <input type="checkbox" @change="selectAllDomains" :checked="isAllDomainsSelected" />
                </th>
                <th>{{ $t('common.domain') }}</th>
                <th>{{ $t('common.type') }}</th>
                <th>{{ $t('common.status') }}</th>
                <th>{{ $t('common.remark') }}</th>
                <th>{{ $t('common.actions') }}</th>
              </tr>
              </thead>
              <tbody>
              <tr v-for="domain in set.DefDomainListBlackWhite"  :key="domain.BlackWhiteIde">
                <td>
                  <div class="form-check justify-content-center">
                    <input
                        type="checkbox"
                        class="form-check-input m-0"
                        v-model="domain.checked"
                        @click.stop
                    />
                  </div>
                </td>
                <td>
                  <input v-if="domain.editing" type="text" class="form-control form-control-sm" v-model="domain.BlackWhiteDomain">
                  <span v-else>{{ domain.BlackWhiteDomain }}</span>
                </td>
                <td>

                  <label v-if="domain.editing" class="checkbox-label-inline">
                    <input type="checkbox" v-model="domain.isBlacklist">{{ $t('common.blacklist') }}
                  </label>

                  <span  v-else class="badge" :class="domain.isBlacklist ?  'bg-warning' : 'bg-success' ">
                      {{ domain.isBlacklist ? $t('ScanSetting.Page.BlacklistTag') : $t('ScanSetting.Page.WhitelistTag') }}
                    </span>

                </td>
                <td>

                  <label v-if="domain.editing" class="checkbox-label-inline">
                    <input type="checkbox" v-model="domain.isEnabled">{{ $t('common.blacklist') }}
                  </label>




                  <span class="badge"
                        :class="domain.isEnabled ? 'bg-success' : 'bg-secondary'"
                        style="cursor:pointer"
                        @click="domain.isEnabled = !domain.isEnabled"
                        :title="$t('common.clickToToggle')">
                      {{ domain.isEnabled ? $t('common.enabled') : $t('common.disabled') }}
                    </span>
                </td>


                <td>
                  <input v-if="domain.editing" type="text" class="form-control form-control-sm" v-model="domain.BlackWhiteRemarks">
                  <span v-else>{{ domain.BlackWhiteRemarks }}</span>
                </td>
                <td>
                  <button v-if="domain.editing" class="btn btn-sm btn-success me-1" @click="saveBlackWhiteDomain(domain)">{{ $t('common.save') }}</button>
                  <button v-if="domain.editing" class="btn btn-sm btn-secondary me-1" @click="cancelEditDomain(domain)">{{ $t('common.cancel') }}</button>
                  <button  v-if="!domain.editing"  class="btn btn-sm btn-outline-primary me-1" @click="editDomain(domain)">{{ $t('common.edit') }}</button>
                  <button  class="btn btn-sm btn-outline-danger" @click="deleteDomain(domain.BlackWhiteIde)">{{ $t('common.delete') }}</button>
                </td>
              </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <!-- 保存/撤销按钮已上移到页面顶部的常驻操作栏（2026-10-19 用户要求），本页不再重复放一套 -->
    </div>

    <!-- .settings-content 的收口（2026-10-20）：必须紧跟在**最后一个 tab 面板**（高级设置）之后。
         放早了 → 后面的面板变成兄弟节点、操作栏被挤成 22px 宽而看不见；放晚了 → 会把 fixed 定位的
         弹窗/右键菜单也圈进滚动容器里。下面两个 v-if 模态框与节点右键菜单刻意留在外面。 -->
    </div>

    <!-- 匹配替换规则 添加/编辑 模态框 -->
    <div v-if="othSet.showRuleModal" class="modal-overlay" @click.self="closeRuleModal">
      <div class="modal-dialog-custom" style="max-width:520px; width:100%;">
        <div class="modal-content-custom">

          <div class="modal-header-custom">
            <h5 class="modal-title-custom">
              {{ othSet.ruleModalMode === 'add' ? $t('ScanSetting.Page.AddReplaceRule') : $t('ScanSetting.Page.EditReplaceRule') }}
            </h5>
            <button type="button" class="btn-close-custom" @click="closeRuleModal">&times;</button>
          </div>

          <div class="modal-body-custom rule-modal-body">

            <!-- 类型 -->
            <div class="rule-modal-field">
              <label class="rule-modal-label">{{ $t('common.type') }}</label>
              <select class="form-select rule-modal-input-full"
                      v-model="othSet.ruleModalForm.Type">
                <option :value="0">{{ $t('common.requestHeaders') }}</option>
                <option :value="1">{{ $t('common.requestBody') }}</option>
                <option :value="2">{{ $t('common.paramName') }}</option>
                <option :value="3">{{ $t('common.paramValue') }}</option>
                <option :value="4">{{ $t('common.responseHeaders') }}</option>
                <option :value="5">{{ $t('common.responseBody') }}</option>
                <option :value="6">{{ $t('common.firstLineRequest') }}</option>
              </select>
            </div>

            <!-- 指定URL -->
            <div class="rule-modal-field">
              <label class="rule-modal-label">
                {{ $t('common.specifiedUrl') }}
                <span class="rule-modal-label-hint">{{ $t('ScanSetting.Page.AllUrlHint') }}</span>
              </label>
              <input type="text"
                     class="form-control rule-modal-input-full"
                     v-model="othSet.ruleModalForm.SpecifyUrl"
                     :placeholder="$t('ScanSetting.Page.UrlWildcardExample')">
            </div>

            <!-- 匹配规则 -->
            <div class="rule-modal-field">
              <label class="rule-modal-label">
                {{ $t('common.matchRule') }}
                <span class="rule-modal-label-hint">{{ $t('ScanSetting.Page.AllContentHint') }}</span>
              </label>
              <textarea class="form-control rule-modal-textarea rule-modal-input-full"
                        v-model="othSet.ruleModalForm.MatchRules"
                        rows="4"
                        :placeholder="$t('ScanSetting.Page.MatchRulePlaceholder')">
          </textarea>
            </div>

            <!-- 替换内容 -->
            <div class="rule-modal-field">
              <label class="rule-modal-label">{{ $t('ScanSetting.Page.ReplaceWith') }}</label>
              <textarea class="form-control rule-modal-textarea rule-modal-input-full"
                        v-model="othSet.ruleModalForm.ReplaceContent"
                        rows="4"
                        :placeholder="$t('ScanSetting.Page.ReplacePlaceholder')">
          </textarea>
            </div>

            <!-- 状态 + 正则 同行 -->
            <div class="rule-modal-bottom-row">
              <!-- 状态 -->
              <div class="rule-modal-bottom-field">
                <label class="rule-modal-label">{{ $t('common.status') }}</label>
                <select class="form-select rule-modal-input-full"
                        v-model="othSet.ruleModalForm.MatchRulesStatus">
                  <option :value="true">{{ $t('common.enabled') }}</option>
                  <option :value="false">{{ $t('common.disabled') }}</option>
                </select>
              </div>

              <!-- 正则美化勾选框 -->
              <div class="rule-modal-bottom-field">
                <label class="rule-modal-label">{{ $t('ScanSetting.Page.MatchMode') }}</label>
                <label class="rule-modal-checkbox-wrap">
                  <input type="checkbox" v-model="othSet.ruleModalForm.IsRegex">
                  <span class="rule-modal-checkbox-box">
                <svg width="10" height="10" viewBox="0 0 24 24" fill="none"
                     stroke="currentColor" stroke-width="3">
                  <polyline points="20 6 9 17 4 12"/>
                </svg>
              </span>
                  <span class="rule-modal-checkbox-text">{{ $t('ScanSetting.Page.UseRegex') }}</span>
                </label>
              </div>
            </div>

          </div>

          <div class="modal-footer-custom">
            <button type="button" class="btn btn-secondary" @click="closeRuleModal">{{ $t('common.cancel') }}</button>
            <button type="button" class="btn btn-primary" @click="confirmRuleModal">
              {{ othSet.ruleModalMode === 'add' ? $t('common.add') : $t('common.save') }}
            </button>
          </div>

        </div>
      </div>
    </div>

    <!--引擎节点右键菜单（扫描节点 + AI 引擎节点共用，2026-09-06 重构：
        新增 退出进程/停用节点/查看节点详情，既有项全部实现；移除无后端的集群控制器/控制器重启项） -->
    <div v-if="contextMenu.show"
         class="custom-context-menu"
         :style="{ top: contextMenu.y + 'px', left: contextMenu.x + 'px' }"
         v-ctx-fit>
      <ul class="menu-list">
        <!-- 刷新（2026-12-22 用户要求）：固定放最上面；请求控制器重推 GetSetConfig。
             列表为空时在卡片区域右键也能弹出，用来区分"控制器还没推过来"与"真的没有节点在线" -->
        <li class="menu-item" @click="handleAction('refreshNodes')">{{ $t('common.refresh') }}</li>
        <template v-if="contextMenu.activeNode">
          <li class="menu-item divider"></li>
          <li class="menu-item" @click="handleAction('viewNodeDetail')">{{ $t('ScanSetting.Page.ViewNodeDetail') }}</li>
          <li class="menu-item" @click="handleAction('restartNodeEngine')">{{ $t('ScanSetting.Page.RestartNodeEngine') }}</li>
          <li class="menu-item" @click="handleAction('toggleNodeAvailable')">
            {{ contextMenu.activeNode?.Available === false ? $t('ScanSetting.Page.RestoreNode') : $t('ScanSetting.Page.DeactivateNode') }}
          </li>
          <li class="menu-item danger" @click="handleAction('exitNodeProcess')">{{ $t('ScanSetting.Page.ExitProcess') }}</li>
          <!-- 吊销证书（2026-09-19）：吊销后该节点无法续签或重连，且**立即断开在线连接**。
               用于节点被入侵/机器退役等安全事件响应；误操作需重新给该节点配注册令牌才能回来。 -->
          <li class="menu-item danger" @click="handleAction('revokeNodeCert')">{{ $t('ScanSetting.Page.RevokeNodeCert') }}</li>
          <li class="menu-item divider"></li>
          <li class="menu-item" @click="handleAction('clearNodeHosts')">{{ $t('ScanSetting.Page.ClearNodeHosts') }}</li>
          <li class="menu-item" @click="handleAction('restoreNodeDNS')">{{ $t('ScanSetting.Page.RestoreNodeDns') }}</li>
        </template>
      </ul>
    </div>

    <!-- 节点详情弹窗（2026-09-06 新增） -->
    <div v-if="nodeDetail.show" class="modal-overlay" @click.self="nodeDetail.show = false">
      <div class="modal-dialog-custom">
        <div class="modal-content-custom">
          <div class="modal-header-custom">
            <h5 class="modal-title-custom">节点详情（{{ nodeDetail.nodeType === 'ai' ? $t('ScanSetting.Page.AiEngineNodeShort') : $t('ScanSetting.Page.ScanNode') }}）</h5>
            <button type="button" class="btn-close-custom" @click="nodeDetail.show = false">&times;</button>
          </div>
          <div class="modal-body-custom">
            <table class="table table-sm settings-table engine-table">
              <colgroup>
                <col style="width: 130px">
                <col style="width: auto">
              </colgroup>
              <tbody>
              <tr><td class="text-muted">{{ $t('common.nodeId') }}</td><td class="cell-ellipsis" :title="nodeDetail.node?.NodeUUID">{{ nodeDetail.node?.NodeUUID }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.nodeName') }}</td><td class="cell-ellipsis" :title="nodeDetail.node?.NodeName">{{ nodeDetail.node?.NodeName }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.version') }}</td><td class="cell-ellipsis" :title="nodeDetail.node?.Version">{{ nodeDetail.node?.Version || '-' }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.nodeIp') }}</td><td class="cell-ellipsis" :title="nodeDetail.node?.NodeIP">{{ nodeDetail.node?.NodeIP }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.hostname') }}</td><td class="cell-ellipsis" :title="nodeDetail.node?.Hostname">{{ nodeDetail.node?.Hostname || '-' }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.status') }}</td><td>
                <span class="badge status-badge" :class="getStatusClass(nodeDetail.node?.NodeStatus ?? '', nodeDetail.node?.Available)">
                  <i :class="getStatusIcon(nodeDetail.node?.NodeStatus ?? '', nodeDetail.node?.Available)"></i>
                  {{ getStatusText(nodeDetail.node?.NodeStatus, nodeDetail.node?.Available) }}
                </span>
              </td></tr>
              <tr><td class="text-muted">{{ $t('common.availability') }}</td><td>{{ nodeDetail.node?.Available === false ? $t('ScanSetting.Page.UnavailableDeactivated') : $t('common.available') }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.cpuCores') }}</td><td>{{ nodeDetail.node?.NodeCPU || '-' }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.cpuUsage') }}</td><td>{{ nodeDetail.nodeType === 'ai' ? ((nodeDetail.node?.CpusPercent ?? 0).toFixed(1) + '%') : ((nodeDetail.node?.NodeCPU ?? '-') + '%') }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.memory') }}</td><td>{{ nodeDetail.nodeType === 'ai' ? ((nodeDetail.node?.MemPercent ?? 0).toFixed(1) + '%') : (nodeDetail.node?.NodeMem || '-') }}</td></tr>
              <tr><td class="text-muted">{{ $t('ScanSetting.Page.RunningTotalTasks') }}</td><td>{{ nodeDetail.node?.RunningTasks ?? 0 }} / {{ nodeDetail.node?.TotalTasks ?? 0 }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.maxConcurrency') }}</td><td>{{ nodeDetail.node?.MaxConcurrency ?? '-' }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.lastHeartbeat') }}</td><td>{{ nodeDetail.node?.LastHeartbeat ? new Date(nodeDetail.node.LastHeartbeat).toLocaleString() : '-' }}</td></tr>
              <!-- 外部工具路径：显示**当前生效**值 = 显式配置优先，未配置则用节点自动探测值（2026-10-19） -->
              <tr><td class="text-muted">{{ $t('ScanSetting.Page.JavaPath') }}</td><td class="cell-ellipsis" :title="effectiveToolPath(nodeDetail.node, 'java')">{{ effectiveToolPath(nodeDetail.node, 'java') }}</td></tr>
              <tr><td class="text-muted">{{ $t('ScanSetting.Page.PythonPath') }}</td><td class="cell-ellipsis" :title="effectiveToolPath(nodeDetail.node, 'python')">{{ effectiveToolPath(nodeDetail.node, 'python') }}</td></tr>
              <tr><td class="text-muted">{{ $t('common.remark') }}</td><td class="cell-ellipsis" :title="nodeDetail.node?.NodeRemarks">{{ nodeDetail.node?.NodeRemarks || '-' }}</td></tr>
              </tbody>
            </table>
          </div>
          <div class="modal-footer-custom">
            <button type="button" class="btn btn-secondary" @click="nodeDetail.show = false">{{ $t('common.close') }}</button>
          </div>
        </div>
      </div>
    </div>

    <!-- API Token权限设置模态框 - 纯 Vue 实现 -->
  </div>

  <!-- 外部工具授权确认弹窗 -->
  <div v-if="showToolAuthModal" class="modal fade show d-block" tabindex="-1" style="z-index: 99999; background: rgba(0,0,0,0.45);">
    <div class="modal-dialog modal-lg modal-dialog-centered">
      <div class="modal-content">
        <div class="modal-header">
          <h5 class="modal-title">{{ $t('ScanSetting.Page.ExternalToolsAuth') }}</h5>
          <button type="button" class="btn-close" @click="showToolAuthModal = false"></button>
        </div>
        <div class="modal-body">
          <p class="text-danger small">{{ $t('ScanSetting.Page.ExternalToolsAuthHint') }}</p>
          <table class="table table-sm table-bordered mb-0">
            <thead>
            <tr><th>{{ $t('common.node') }}</th><th>{{ $t('ScanSetting.Page.Plugins') }}</th><th>{{ $t('ScanSetting.Page.Tools') }}</th><th>{{ $t('common.runtime') }}</th><th>{{ $t('common.fileHash') }}</th></tr>
            </thead>
            <tbody>
            <template v-for="(req, ri) in (toolAuthBatch?.requests || [])" :key="ri">
              <tr v-for="(tool, ti) in (req.tools || [])" :key="ti">
                <td>{{ toolAuthBatch?.nodeUuid || '-' }}</td>
                <td>{{ req.pluginUuid }}</td>
                <td>{{ tool.name }}</td>
                <td>{{ tool.runtime || 'native' }}</td>
                <td class="text-monospace small">{{ (tool.hash || '').slice(0, 16) }}…</td>
              </tr>
            </template>
            </tbody>
          </table>
        </div>
        <div class="modal-footer">
          <button type="button" class="btn btn-danger" @click="confirmToolAuth(false)">{{ $t('common.deny') }}</button>
          <button type="button" class="btn btn-primary" @click="confirmToolAuth(true)">{{ $t('ScanSetting.Page.TrustAndAllow') }}</button>
        </div>
      </div>
    </div>
  </div>

</template>



<style src="@/components/css/ScanSetting.css" scoped></style>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
const { t } = useI18n()

// 以下为占位，实际项目中请保留你原有的 script 部分（set / othSet / 各类方法等），
// 这里只展示 IconBase 的引入方式，请将下面 template 中的内容合并进你现有组件。
import { ref, shallowRef, onMounted, computed, onUnmounted, reactive, toRaw, onBeforeUnmount, watch } from 'vue';
import IconBase from '@/components/other/IconBase.vue'
import HintIcon from '@/components/other/HintIcon.vue'
import TipBubble from '@/components/other/TipBubble.vue' // 富文本气球（运行模式多行说明用 #tip 插槽，2026-10-14）
import { eventBus }  from '@/components/js/utils/eventBus';
import { setPageEncoding } from '@/components/js/utils/pageEncoding'
// 运行模式/控制器地址（2026-11-02 引入；2026-11-10 起**只存本机、不再提交控制器**）：
// 与主进程 eleMain/components/runMode.ts 同口径的纯函数（渲染层不复用主进程模块，保持边界；
// 两边改口径必须同步）
import {
  normalizeSingleModeConfig,
  type SingleModeConfig as BootstrapSingleModeConfig,
} from '@/components/js/utils/singleModeConfig'
import tcpBus from "@/components/js/utils/tcpBus"; // 引入TCP事件总线
import { $alert } from '@/components/js/utils/alert'; //全局弹窗
import { getEncodingType, Log, safeParseMessage } from "@/components/js/tools";
import EncodingMenu from "@/components/subcomponent/Setting/EncodingMenu.vue";
import ApiAuthSetting from "@/components/subcomponent/Setting/ApiAuthSetting.vue"; // API 鉴权（2026-09-30，3.395）
const apiAuthSettingRef = ref<any>(null); // API 设置组件引用（保存配置联动 saveSvcConfig）
// 软件升级设置子页（2026-09-25）：只放配置，动作在 UpdateCenter.vue（tab 15）
import UpdateSettings from "@/components/subcomponent/Update/UpdateSettings.vue";
// 本地组件面板（2026-10-03，B6）：三端释放/守护状态展示 + 手动重启
import ComponentsPanel from "@/components/subcomponent/Setting/ComponentsPanel.vue";
// 专项设置（2026-09-14）：读取走整份 AI 配置（GetAiAgentConfig），保存走窄口径指令
// （SaveAiAuditSpecialConfig，控制器只写这几个 ai.agent.audit* 键；2026-10-24 加离线库开关）
import { fetchAiConfig, saveAiAuditSpecial, getScaOfflineStatus, triggerScaOfflineSync, type ScaOfflineStatus } from '@/components/subcomponent/AiAgent/aiConfigBus';
import {
  SCA_PUBLIC_API_BASE,
  defaultSpecialForm,
  engineText,
  normalizeSpecialForm,
  pickSpecialForm,
  scaText,
  specialPayload,
  type SpecialForm,
} from '@/components/subcomponent/AiAgent/auditSpecialConfig';

// ── 类型定义 ────────────────────────────────────────────────────────────────

interface DBConf {
  DatabaseType: string;
  Host: string;
  DatabasePort: number;
  DatabaseName: string;
  DatabaseUsername: string;
  DatabasePassword: string;
  Options: string;
}

interface DbConnectionResult {
  Success: boolean;
  Message: string;
}

interface ScanNode {
  NodeUUID: string;
  NodeName: string;
  Version?: string;  //节点版本号（2026-09-06 引擎节点管理展示，注册时上报）

  NodeStatus?: string;
  NodeCPU?: number;
  // 节点可用性（2026-09-05 引擎节点管理）：false=已停用（不可用），不参与任务分配/不再拉取任务
  Available?: boolean;

  // AiAgent 心跳运行时字段（阶段4，2026-08-29）：引擎节点管理的 AI 节点表展示用
  CpusPercent?: number;   //CPU 占用百分比 0-100
  MemPercent?: number;    //内存占用百分比 0-100
  RunningTasks?: number;  //正在执行的 AI 任务数
  TotalTasks?: number;    //累计 AI 任务数
  MaxConcurrency?: number;//最大并发任务数（AI 配置）

  editing?: boolean;
  originalName?: string;

  // 外部工具环境（2026-10-19）：JavaPath/PythonPath = **显式配置**（GUI 保存的，
  // 未配置为空）；JavaPathDetected/PythonPathDetected = **节点注册时上报的自动探测值**。
  // 两者分开，界面才能显示"你填的"与"我探测到的"（见控制器 service.scanNodeForGui）。
  JavaPath?: string;
  PythonPath?: string;
  JavaPathDetected?: string;
  PythonPathDetected?: string;

  [key: string]: unknown;
}

/**
 * EditableConfig 用户可编辑配置的**快照**（2026-10-19 新增）。
 *
 * 它是本页"未保存修改"判定的**唯一口径**：collectEditableConfig() 采集、editableSnapshot
 * 转成字符串与控制器最近一次下发的值比对，两者不一致即视为有未保存修改。
 * 控制器再推 GetSetConfig 时就用它把用户正在编辑的内容**贴回去**，避免"刚填好就被下发覆盖"。
 *
 * 注意只收**配置语义**字段：勾选框（<checkbox> 选择状态）、行内编辑中标记、节点 CPU/内存/状态
 * 等运行时字段都不收 —— 收进来会让"点了一下勾选框"也变成"有未保存修改"，并让保护逻辑
 * 把心跳刷新也一起冻住。
 *
 * **运行模式/控制器地址不在其中**（2026-11-10）：它们是本机设置、改动即落盘并立即生效
 * （components:apply-run-mode），没有"未保存修改"这个概念，也不该因为控制器连不上就
 * 一直显示"未保存"。改它们由 applyRunModeNow 负责，与本快照无关。
 */
interface EditableConfig {
  PageEncoding: string;
  ScanConcurrency: string;
  GuiFont: string;
  PacketFont: string;
  SecTestProxyAddress: string; //全局出口代理
  SkipScanDomainIP: string;
  HostsContent: string;
  ScanningRange: string;
  SetDNS: string;
  AllowSourceIPs: string[];
  DefaultCustomProtocolHeader: string;
  DeveloperMode: boolean;
  IntranetDeploy: boolean;
  PassiveSaveMaxDays: number;
  DBConf: DBConf;
  Rules: MatchReplacementRule[];
  Domains: DomainItem[];
  /** 按节点 UUID 记录外部工具路径（显式配置，空串=未配置） */
  ScanNodePaths: Record<string, { java: string; python: string }>;
}

interface GuiConfig {
  TcpKey: string;
  PassiveSaveMaxDays: number;
  DbConnectionResult: DbConnectionResult | null;
  DBConf: DBConf;
  ScanNodeArr: ScanNode[];
  AiAgentArr: ScanNode[]; //在线 AiAgent(AI渗透代理)节点列表（Source=3，随 GetSetConfig 同步）
}

interface SingleModeConfig {
  RunMode: string;
  ControllerConnectionIP: string;
  ControllerConnectionPort: number;
}

interface MatchReplacementRule {
  MatchRulesIde: string;
  Type: number;
  SpecifyUrl: string;
  MatchRules: string;
  ReplaceContent: string;
  MatchRulesStatus: boolean;
  IsRegex: boolean;
  Editing?: boolean;
  checked?: boolean;
  originalData?: Partial<MatchReplacementRule>;
}

interface DomainItem {
  BlackWhiteIde: string;
  Type?: number;
  BlackWhiteDomain: string;
  isBlacklist: boolean;
  BlackWhiteRemarks: string;
  isEnabled: boolean;
  IsRegex?: boolean;
  editing: boolean;
  checked?: boolean;
  originalData?: Partial<DomainItem>;
}

interface NewDomain {
  isEnabled: boolean;
  BlackWhiteDomain: string;
  isBlacklist: boolean;
  BlackWhiteRemarks: string;
  editing: boolean;
}

interface SetState {
  PageEncoding: string;
  ScanConcurrency: string;
  SystemFonts: string[];
  GuiFont: string;
  PacketFont: string;
  EncodingGroups: unknown[];
  SecTestProxyAddress: string; //全局出口代理
  SkipScanDomainIP: string;
  HostsContent: string;
  ScanningRange: string;
  SetDNS: string;
  AllowSourceIPs: string[];
  DefaultCustomProtocolHeader: string;
  GuiConfig: GuiConfig;
  DeveloperMode: boolean;
  /** 部署模式（2026-10-19）：true=内网部署（不再连接用户中心），false=互联网部署（默认） */
  IntranetDeploy: boolean;
  SingleModeConfig: SingleModeConfig;
  DefMatchReplacementRules: MatchReplacementRule[];
  newRule: MatchReplacementRule;
  DefDomainListBlackWhite: DomainItem[];
  newDomain: NewDomain;
}

interface OthSet {
  ScanLogActiveTab: string;
  SelectedEngineId: string;
  SelectedFunction: string;
  FunctionCommand: string;
  FunctionResult: string;
  showRuleModal: boolean;
  ruleModalMode: 'add' | 'edit';
  ruleModalTarget: MatchReplacementRule | null;
  resultCollapsed: boolean;
  ruleModalForm: {
    Type: number;
    SpecifyUrl: string;
    MatchRules: string;
    ReplaceContent: string;
    MatchRulesStatus: boolean;
    IsRegex: boolean;
  };
}

interface TcpSendPayload {
  CommandA: string;
  Data: unknown;
}

interface TcpMessage {
  CommandA: string;
  Data: unknown;
}

// ── 初始化 ──────────────────────────────────────────────────────────────────

// 保存取消订阅函数，组件销毁时调用
let unsubscribeTcp: (() => void) | null = null;

//打印日志 参数3 0=扫描日志 1=重要日志
/*function Log(Tips1,Tips2,level) {
  eventBus.emit('updateTipMsg',Tips1, Tips2,level);
}*/

const emit = defineEmits<{
  (e: 'update:globalFont', value: string): void;
}>();

// 假设你的 set 数据是从外部传入或已有的
// const props = defineProps(['set']);

// 1. 定义右键菜单的状态（响应式）
const contextMenu = reactive<{
  show: boolean;
  x: number;
  y: number;
  activeNodeId: string | null;
  activeNode: ScanNode | null;
  activeNodeType: 'scan' | 'ai';
}>({
  show: false,
  x: 0,
  y: 0,
  activeNodeId: null,
  activeNode: null,
  activeNodeType: 'scan',
});

// 2. 打开菜单（2026-09-06：携带节点对象与类型，扫描节点/AI 引擎节点共用）
// ── 开放注册窗口（2026-09-19）────────────────────────────────────────────
// 与控制器四条指令对接：GetEnrollWindow / SetEnrollWindow / GetNodeRegistry / RevokeNodeCert。
// 设计约定：注册成功**不弹窗**（用户明确要求不要频繁弹窗），新节点直接出现在节点列表里。
// 同身份冲突待确认项（控制器 GetEnrollWindow / SetEnrollWindow 回包里的 conflicts）。
// 场景：把节点目录拷到新机器后两台同时在线 → 新机器被 409 拒，控制器记下这一条等人确认。
interface EnrollConflict {
  uuid: string
  role: string
  oldAddr: string
  newAddr: string
  since: string
  count: number
}
const enrollWindow = reactive<{ open: boolean; expiresAt: string; secret: string; loading: boolean; nodeCount: number; v2Enabled: boolean; passwordless: boolean; mode: any; conflicts: EnrollConflict[] }>({
  open: false, expiresAt: '', secret: '', loading: false, nodeCount: 0, v2Enabled: false, passwordless: false, mode: null, conflicts: [],
})
// ── 传输模式胶囊（2026-09-19）────────────────────────────────────────────
// v1 = 只有共享密钥（节点用 TcpKey 直接注册）；v1+v2 = v2 已启用但还有节点在 v1；
// v2 = 全部走证书。自动升级倒计时来自控制器（三类节点齐备后 2 小时）。
const modePillText = computed<string>(() => {
  const m = enrollWindow.mode
  if (!m || !m.v2Enabled) {
    return m?.allTypesSeen && m?.upgradeAt
      ? t('ScanSetting.Mode.V1Countdown', { time: modeCountdown.value })
      : t('ScanSetting.Mode.V1')
  }
  if (m.upgradePending) return t('ScanSetting.Mode.Pending')
  if (m.mode === 'v2') return t('ScanSetting.Mode.V2')
  return t('ScanSetting.Mode.V1V2', { n: m.v1NodeCount })
})
const modePillClass = computed<string>(() => {
  const m = enrollWindow.mode
  if (!m || !m.v2Enabled) return 'mode-pill-v1'
  if (m.upgradePending) return 'mode-pill-pending'
  return m.mode === 'v2' ? 'mode-pill-v2' : 'mode-pill-mixed'
})
const modePillTitle = computed<string>(() => {
  const m = enrollWindow.mode
  if (!m) return ''
  if (!m.v2Enabled) {
    return t('ScanSetting.Mode.TipV1') + (m.upgradeAt ? '\n' + t('ScanSetting.Mode.TipCountdown', { time: modeCountdown.value }) : '')
  }
  return t('ScanSetting.Mode.TipV2', { v1: m.v1NodeCount, v2: m.v2NodeCount })
})

// ── 当前状态胶囊（2026-09-19）─────────────────────────────────────────────
// 用户反馈：状态原来在正文里单独一行、和「开放注册」标题离得远，还要和开关对照着看。
// 现在提到**标题行**做成胶囊，三种状态一眼可辨（未启用 v2 / 开放中 / 已关闭）。
const enrollStatusText = computed<string>(() => {
  if (!enrollWindow.v2Enabled) return t('ScanSetting.Enroll.V2Off')
  if (enrollWindow.open) {
    // 免口令窗口要说清"现在谁都能注册"，不能只显示"开放中"（两种模式的风险完全不同）
    const base = enrollWindow.passwordless
      ? t('ScanSetting.Enroll.PasswordlessOn')
      : t('ScanSetting.Enroll.Open')
    return enrollCountdownText.value ? base + ' · ' + enrollCountdownText.value : base
  }
  return t('ScanSetting.Enroll.Closed')
})
const enrollStatusClass = computed<string>(() => {
  if (!enrollWindow.v2Enabled) return 'status-pill-off'
  if (!enrollWindow.open) return 'status-pill-closed'
  // 免口令窗口是"任何人凭地址就能进来"，用更强的警示色与口令模式区分
  return enrollWindow.passwordless ? 'status-pill-danger' : 'status-pill-open'
})
/** 状态胶囊旁的提示：只在"未启用 v2"或"开放中"时才有可讲的东西，关闭时不必占位 */
const enrollStatusHint = computed<string>(() => {
  if (!enrollWindow.v2Enabled) return t('ScanSetting.Enroll.V2OffHint')
  if (!enrollWindow.open) return ''
  return enrollWindow.passwordless
    ? t('ScanSetting.Enroll.PasswordlessStatusHint')
    : t('ScanSetting.Enroll.TokenHint')
})
// 自动升级倒计时（每秒刷新，复用开放注册那个定时器）
const modeCountdown = ref<string>('')
const refreshModeCountdown = (): void => {
  const at = enrollWindow.mode?.upgradeAt
  if (!at) { modeCountdown.value = ''; return }
  const left = new Date(at).getTime() - Date.now()
  if (left <= 0) { modeCountdown.value = '0:00:00'; return }
  const h = Math.floor(left / 3600000)
  const mi = Math.floor((left % 3600000) / 60000)
  const sec = Math.floor((left % 60000) / 1000)
  modeCountdown.value = `${h}:${String(mi).padStart(2, '0')}:${String(sec).padStart(2, '0')}`
}

// 底部状态栏提示（用户不会去看 F12 控制台，非关键信息必须走这里；只有重要信息才用 $alert 弹窗）
const tip = (msg: string): void => { try { tcpBus.emitMsgTips('', msg, 1) } catch (e) { console.error('[Enroll] emitMsgTips 失败:', e) } }
/**
 * 最近一次窗口操作的意图（2026-11-10）：回包只有 window 状态，分不清"刚才是重新生成口令
 * 还是开了免口令窗口"，而这两种都要给**不同**的确认提示（前者会让旧口令作废）。
 */
let enrollAction: 'token' | 'passwordless' | 'rotate' | '' = ''
// 倒计时：每秒刷新一次显示文本（到期后自动把状态置为关闭，与控制器行为一致）
const enrollCountdownText = ref<string>('')
let enrollTimer: any = null
const refreshEnrollCountdown = (): void => {
  if (!enrollWindow.open || !enrollWindow.expiresAt) { enrollCountdownText.value = ''; return }
  const left = new Date(enrollWindow.expiresAt).getTime() - Date.now()
  if (left <= 0) {
    enrollWindow.open = false
    enrollWindow.secret = ''
    // 免口令窗口到期也要复位：否则"窗口已关"但模式仍是免口令，界面提示会自相矛盾
    enrollWindow.passwordless = false
    enrollCountdownText.value = ''
    return
  }
  const h = Math.floor(left / 3600000)
  const m = Math.floor((left % 3600000) / 60000)
  const sec = Math.floor((left % 60000) / 1000)
  enrollCountdownText.value = `${h > 0 ? h + ':' : ''}${String(m).padStart(2, '0')}:${String(sec).padStart(2, '0')}`
}
// 查询窗口状态（打开设置页时调用一次；60s 定时器与"切到高级设置"也会补查）
// 定义在 startEnrollTimer **之前**：定时器回调里要用它，虽然延迟执行不会有 TDZ 问题，
// 但本项目有过"watch 立即跑 getter 撞上后声明的 const"导致白屏的先例，顺序上不冒险。
const queryEnrollWindow = (): void => {
  try {
    window.api?.TcpSend('MainGui', 'GetEnrollWindow', '', '', JSON.stringify({ CommandA: 'GetEnrollWindow', Data: {} }))
      .catch((err: any) => console.error('[Enroll] 查询开放注册状态失败:', err))
  } catch (err) {
    console.error('[Enroll] 查询开放注册状态异常:', err)
  }
}
const startEnrollTimer = (): void => {
  if (enrollTimer) return
  // 每 60 秒补查一次窗口状态：同身份冲突（换机器后旧机器还在线）是**节点自己重试**产生的，
  // 面板停在原地不会自己刷新——不补查的话，用户必须切一次 tab 才能看到"门外那台机器"。
  // 只在面板挂载期间跑（1s 一次倒计时本来就在跑），额外开销是一次 60s 的查询。
  let ticks = 0
  enrollTimer = setInterval(() => {
    refreshEnrollCountdown()
    refreshModeCountdown()
    if (++ticks >= 60) {
      ticks = 0
      queryEnrollWindow()
    }
  }, 1000)
}
const stopEnrollTimer = (): void => {
  if (enrollTimer) { clearInterval(enrollTimer); enrollTimer = null }
}
// 开关窗口：打开时按默认 2 小时生成口令
const onToggleEnrollWindow = (ev: Event): void => {
  const target = ev.target as HTMLInputElement
  const wantOpen = target.checked
  // v2 证书认证未启用时，这个开关无处生效：**不静默失败**，直接在底部状态栏说明原因与替代做法
  if (!enrollWindow.v2Enabled) {
    target.checked = false
    tip(t('ScanSetting.Enroll.V2OffTip'))
    return
  }
  enrollWindow.loading = true
  enrollAction = 'token'
  const payload = JSON.stringify({ CommandA: 'SetEnrollWindow', Data: { open: wantOpen, hours: 2 } })
  window.api?.TcpSend('MainGui', 'SetEnrollWindow', '', '', payload)
    .catch((err: any) => {
      tip(t('ScanSetting.Enroll.FailedTip') + (err?.message || String(err)))
      target.checked = !wantOpen // 失败回滚开关状态
    })
    .finally(() => { enrollWindow.loading = false })
}

/**
 * onTogglePasswordless 打开/关闭「免注册口令注册」（2026-11-10）。
 *
 * 打开 = 一个**10 分钟**的窗口，窗口内节点只要 IP+端口就能注册（控制器白名单非空时仍按
 * 白名单拦）。它是同一个窗口槽位的另一种模式：开启后当前口令立即作废（控制器侧会吊销），
 * 所以两个开关互斥，界面按 `open && !passwordless` / `open && passwordless` 展示。
 */
const onTogglePasswordless = (ev: Event): void => {
  const target = ev.target as HTMLInputElement
  const want = target.checked
  if (!enrollWindow.v2Enabled) {
    target.checked = false
    tip(t('ScanSetting.Enroll.V2OffTip'))
    return
  }
  enrollWindow.loading = true
  enrollAction = 'passwordless'
  const data = want
    // 10 分钟是控制器侧的硬上限（tcpsec.MaxPasswordlessEnrollTTL），这里把默认值写明
    ? { open: true, passwordless: true, minutes: 10 }
    // 关掉免口令 = 关窗口（不是切回口令模式：那样会静默生成一枚用户没要的口令）
    : { open: false }
  const payload = JSON.stringify({ CommandA: 'SetEnrollWindow', Data: data })
  window.api?.TcpSend('MainGui', 'SetEnrollWindow', '', '', payload)
    .catch((err: any) => {
      tip(t('ScanSetting.Enroll.PasswordlessFailedTip') + (err?.message || String(err)))
      target.checked = !want
    })
    .finally(() => { enrollWindow.loading = false })
}

/**
 * rotateEnrollToken 重新生成注册口令（2026-11-10）。
 *
 * 为什么需要：命令行 `TestSecController enroll open --hours 2` 在**另一个进程**里创建窗口，
 * 明文只打印在那个终端里，控制器磁盘只存哈希 —— GUI 永远读不回来。唯一合法拿到明文的路径
 * 就是让控制器**重建**一次窗口（旧口令同时作废），这里显式提供这个动作。
 */
const rotateEnrollToken = (): void => {
  enrollWindow.loading = true
  enrollAction = 'rotate'
  const payload = JSON.stringify({ CommandA: 'SetEnrollWindow', Data: { open: true, hours: 2, rotate: true } })
  window.api?.TcpSend('MainGui', 'SetEnrollWindow', '', '', payload)
    .catch((err: any) => {
      tip(t('ScanSetting.Enroll.RotateFailedTip') + (err?.message || String(err)))
    })
    .finally(() => { enrollWindow.loading = false })
}

// 处理"同身份从新地址接入被拒"的待确认项（2026-11-10）。
// allow=true  → 控制器踢掉该 UUID 的旧在线连接，新机器下一轮重连即可接管；
// allow=false → 只让控制器清掉这条提示（旧连接继续占着，用户自己决定是否停掉旧机器）。
const resolveConflict = (uuid: string, allow: boolean): void => {
  if (!uuid) return
  enrollWindow.loading = true
  const payload = JSON.stringify({ CommandA: 'ResolveIdentityConflict', Data: { nodeUUID: uuid, allow } })
  window.api?.TcpSend('MainGui', 'ResolveIdentityConflict', '', '', payload)
    .catch((err: any) => {
      tip(t('ScanSetting.Enroll.ConflictFailedTip') + (err?.message || String(err)))
    })
    .finally(() => { enrollWindow.loading = false })
}

// 吊销节点证书（右键菜单）：吊销后无法续签/重连，且立即断开在线连接
const revokeNodeCert = (node: ScanNode | null): void => {
  if (!node?.NodeUUID) return
  const payload = JSON.stringify({ CommandA: 'RevokeNodeCert', Data: { nodeUUID: node.NodeUUID } })
  window.api?.TcpSend('MainGui', 'RevokeNodeCert', '', '', payload)
    .catch((err: any) => console.error('[Enroll] 吊销节点证书失败:', err))
}

// 2026-12-22：node 可为 null（在表格/卡片空白区域右键，仅提供「刷新」）
const onContextMenu = (event: MouseEvent, node: ScanNode | null, nodeType: 'scan' | 'ai'): void => {
  contextMenu.show = true;
  contextMenu.x = event.clientX;
  contextMenu.y = event.clientY;
  contextMenu.activeNodeId = node?.NodeUUID ?? null;
  contextMenu.activeNode = node;
  contextMenu.activeNodeType = nodeType;
};

// 刷新引擎节点列表（2026-12-22 用户要求：右键菜单最上面「刷新」）
// 向控制器发 GetGuiConfig → 控制器回推 GetSetConfig（UUIDConf.GuiConfig.ScanNodeArr / AiAgentArr）。
// 列表为空时在卡片空白区域右键也能触发，用来区分"控制器还没推过来"与"真的没有节点在线"。
function refreshNodeList(): void {
  try {
    const req = { CommandA: 'GetGuiConfig', Data: {} };
    window.api?.TcpSend('MainGui', req.CommandA, '', '', JSON.stringify(req))?.catch?.(() => {});
    tip(t('common.refreshing'));
  } catch (err) {
    console.error('[设置菜单] 请求刷新节点列表失败:', err);
  }
}

// 3. 关闭菜单
const closeContextMenu = (): void => {
  contextMenu.show = false;
};

// 节点详情弹窗状态（2026-09-06）
const nodeDetail = reactive<{ show: boolean; node: ScanNode | null; nodeType: 'scan' | 'ai' }>({
  show: false,
  node: null,
  nodeType: 'scan',
});

// 常用功能执行超时兜底定时器（2026-09-06）：10 秒起提示「已等待 N 秒」，防永久「请耐心等待」
let functionResultTimer: ReturnType<typeof setInterval> | null = null;

// 2026-09-06：双通道兜底——App.vue 全局入口转发的 excCommand 结果（window 事件）。
// 实测回包已到达渲染层但组件级 tcpBus 订阅未更新结果区，此通道保证结果一定显示。
function onGlobalExcResult(e: Event): void {
  const detail = (e as CustomEvent).detail;
  console.log('[设置菜单][全局事件] 收到 exc-command-result:', typeof detail === 'string' ? detail.slice(0, 120) : detail);
  if (functionResultTimer) { clearInterval(functionResultTimer); functionResultTimer = null; }
  const resultData = typeof detail === 'string' ? detail : JSON.stringify(detail);
  othSet.FunctionResult = nl2br(resultData);
  othSet.resultCollapsed = false; // 结果到达自动展开，防止折叠状态吞掉结果
  console.log('[设置菜单][全局事件] FunctionResult 已更新（前100字）:', String(othSet.FunctionResult).slice(0, 100));
  // 2026-09-06：DOM 直写兜底——绕过 Vue 响应式，确保结果区必然显示
  writeResultToDom(resultData);
}

// writeResultToDom 直接把结果写入执行结果区块 DOM（绕过任何 Vue 响应式异常）
function writeResultToDom(resultData: string): void {
  try {
    const wrap = document.querySelector('.execution-result') as HTMLElement | null;
    if (wrap) wrap.style.display = '';
    const pre = document.querySelector('.execution-result-body pre') as HTMLElement | null;
    if (pre) {
      pre.innerText = resultData;
      console.log('[设置菜单][DOM直写] 结果区已直接写入（前60字）:', resultData.slice(0, 60));
    } else {
      console.log('[设置菜单][DOM直写] 未找到结果区元素（v-if 未渲染时由 Vue 更新接管）');
    }
  } catch (err) {
    console.error('[设置菜单][DOM直写] 失败:', err);
  }
}

let TcpSend: TcpSendPayload = {
  CommandA: "",
  Data: {},
};

// 外部工具授权确认弹窗状态
const showToolAuthModal = ref(false);
const toolAuthBatch = ref<any>(null);

// 当前选中的扫描节点（环境设置按节点绑定）
const selectedEngine = computed<any>(() => {
  if (!othSet.SelectedEngineId) return null;
  return set.GuiConfig.ScanNodeArr.find((e: any) => e.NodeUUID === othSet.SelectedEngineId) || null;
});

// 2026-09-06：当前选中的是否为 AI 引擎节点（AiAgent）——常用功能两者都支持，
// 外部工具环境（java/python）仅扫描节点需要配置
const isSelectedAiAgent = computed<boolean>(() => {
  if (!othSet.SelectedEngineId) return false;
  return !set.GuiConfig.ScanNodeArr.some((e: any) => e.NodeUUID === othSet.SelectedEngineId);
});

async function confirmToolAuth(allowed: boolean): Promise<void> {
  const guiUuid: string = await window.api?.getGuiUuid?.() || '';
  const batch = toolAuthBatch.value;
  const decisions: any[] = [];
  (batch?.requests || []).forEach((r: any) => {
    (r.tools || []).forEach((t: any) => {
      decisions.push({ pluginUuid: r.pluginUuid, tool: t.name, hash: t.hash, allowed });
    });
  });
  const payload = { CommandA: 'ToolAuthConfirm', Data: { nodeUuid: batch?.nodeUuid || '', guiUuid, decisions } };
  window.api?.TcpSend('MainGui', 'ToolAuthConfirm', batch?.nodeUuid || 'scan', '', JSON.stringify(payload));
  showToolAuthModal.value = false;
}

function queryToolAuth(): void {
  window.api?.TcpSend('MainGui', 'QueryToolAuthRequests', '', '', JSON.stringify({ CommandA: 'QueryToolAuthRequests', Data: {} }));
}

//其他设置,这个设置信息不会回传到控制器
const othSet = reactive<OthSet>({
  ScanLogActiveTab: 'BasicSettings',
  resultCollapsed: false,
  SelectedEngineId: '', // 选择引擎节点常用功能相关数据
  SelectedFunction: '',
  FunctionCommand: '',
  FunctionResult: '',
  showRuleModal: false,
  ruleModalMode: 'add',   // 'add' | 'edit'
  ruleModalTarget: null,  // 编辑时指向原始 rule 对象
  ruleModalForm: {
    Type: 0,
    SpecifyUrl: '*',
    MatchRules: '',
    ReplaceContent: '',
    MatchRulesStatus: true,
    IsRegex: false,
  },
});

/**
 * 切到「高级设置」时补查一次开放注册窗口（2026-11-10）。
 *
 * 组件只在挂载时查一次，而设置页常常是"先打开、后连上控制器"：那次查询落空后，
 * 用户切到本页看到的是默认值「已关闭」——即便控制器那边窗口正开着（例如命令行刚开、
 * 或另一个运维刚在别处打开）。补这一次查询让面板状态始终与控制器一致。
 */
watch(
    () => othSet.ScanLogActiveTab,
    (tab) => { if (tab === 'AdvancedSetting') queryEnrollWindow() },
);

const set = reactive<SetState>({
  PageEncoding: 'Auto',
  ScanConcurrency: "10", //扫描并发量
  SystemFonts: [],
  GuiFont: "宋体",
  PacketFont: "宋体",
  EncodingGroups: [], // 用于存储带分组的编码网页编码下拉框
  SecTestProxyAddress: '', //全局出口代理
  SkipScanDomainIP: '',
  HostsContent: '',
  ScanningRange: '',
  SetDNS: '',
  AllowSourceIPs: [], //白名单ip访问地址
  DefaultCustomProtocolHeader: '', //默认协议头 DefaultCustomProtocolHeader
  // 节点配置相关

  GuiConfig: {
    TcpKey: '',
    PassiveSaveMaxDays: 7,

    DbConnectionResult: null, //对象中值{Success: false,Message: '',}
    DBConf: { // PostSql、Mysql配置
      DatabaseType: 'sqlite',
      Host: '127.0.0.1',
      DatabasePort: 5432,
      DatabaseName: 'TestSecScan',
      DatabaseUsername: 'root',
      DatabasePassword: '',
      Options: 'sslmode=disable',
    },
    ScanNodeArr: [], // 扫描引擎节点数据
    AiAgentArr: [], // AI 引擎节点数据（AiAgent，Source=3）
  },
  DeveloperMode: false,
  IntranetDeploy: false, // 部署模式：默认互联网部署（会连接用户中心）
  SingleModeConfig: { // 单机模式配置
    RunMode: 'single',
    ControllerConnectionIP: '127.0.0.1',
    ControllerConnectionPort: 8812,
  },

  DefMatchReplacementRules: [], // 匹配规则数据
  newRule: { // 新规则数据
    MatchRulesIde: '',
    Type: 0,
    SpecifyUrl: '',
    MatchRules: '',
    ReplaceContent: '',
    MatchRulesStatus: true,
    IsRegex: true,
  },
  // 黑白名单域名列表数据（2026-10-19）：**不在前端硬编码任何默认域名**。
  // 内置默认黑名单域名由控制器在「首次安装/首次启动」**一次性种入**并随配置下发
  // （见控制器 service/DefaultBlackWhiteDomains.go）；这里原来的 example.com / malicious.com
  // 是联调期的假数据 —— 既会被第一次配置下发覆盖（等于摆设），又容易让人误以为真，故删除。
  // 用户把默认域名删空后，控制器不会再种入，界面就应该是空的。
  DefDomainListBlackWhite: [],
  // 新增：单独保存"正在添加的域名"的输入数据
  newDomain: {
    isEnabled: true,   //启用=true 禁用=false
    BlackWhiteDomain: '',
    isBlacklist: true, // 默认为黑名单
    BlackWhiteRemarks: '',
    editing: true,
  },
});

const allowIPsText = computed<string>({
  get() {
    return set.AllowSourceIPs?.join('\n') || '';
  },
  set(val: string) {
    set.AllowSourceIPs = val
        .split('\n')
        .map((v) => v.trim())
        .filter((v) => v);
  },
});

// 域名表格全选状态
const isAllDomainsSelected = computed<boolean>(
    () =>
        set.DefDomainListBlackWhite.length > 0 &&
        set.DefDomainListBlackWhite.every((d) => d.checked)
);

// 域名表格全选/取消全选
function selectAllDomains(event: Event): void {
  const checked = (event.target as HTMLInputElement).checked;
  set.DefDomainListBlackWhite.forEach((d) => { d.checked = checked; });
}

//选中全部正则替换
function selectAllReplaceRules(): void {
  const allSelected = set.DefMatchReplacementRules.every((r) => r.checked);
  set.DefMatchReplacementRules.forEach((r) => { r.checked = !allSelected; });
}

// 运行模式取值归一（2026-10-04）：统一走 singleModeConfig.ts 的纯函数
// （2026-11-02 从本文件内联函数提取：设置页启动引导也要用同一套归一化口径）

// ===== 未保存修改：判定 + 下发保护（2026-10-19）=================================
//
// 用户反馈：**正在改设置时控制器又下发一份配置，刚填好的内容立刻被覆盖**。
// 真因：控制器会周期性地（注册/心跳/其它 GUI 保存后）推 GetSetConfig，而本文件的
// TcpSetDataJson 是"无脑整份覆盖"，用户正在输入的输入框、刚勾的开关全被刷回旧值。
//
// 处理方式（capture → apply → restore）：
//   ① 下发到达时先判定"本地有没有未保存修改"（editableSnapshot vs remoteSnapshot）；
//   ② 有 → 先把本地值捞出来，照常全量应用下发内容（**节点列表/状态必须继续刷新**——
//      否则节点上下线、CPU/内存都会卡住），再把本地值贴回**新的**节点条目上；
//   ③ 没有 → 照常全量应用，并把这次的下发值记为"当前基线"。
//
// 为什么用"比对快照"而不是"打脏标记"：用户把值改回去（或点两下开关回到原样）时，
// 脏标记会一直是脏的，页面就永远显示"有未保存修改"；比对内容则自动归零。

/** collectEditableConfig 采集用户可编辑配置（本页"未保存修改"判定的唯一口径，见 EditableConfig 注释） */
function collectEditableConfig(): EditableConfig {
  const scanNodePaths: Record<string, { java: string; python: string }> = {};
  for (const n of (set.GuiConfig.ScanNodeArr || [])) {
    scanNodePaths[n.NodeUUID] = {
      java: String(n.JavaPath ?? ''),
      python: String(n.PythonPath ?? ''),
    };
  }
  // ⚠️ 数值字段必须**归一化类型**：`<input type="number">` 上的 v-model 会按 Vue 的规则
  //   自动转成 number（`castToNumber = number || props.type === 'number'`），于是"用户输入 10"
  //   得到数字 10，而控制器下发的是字符串 "10" —— 不归一化就会在"改一下又改回来"之后
  //   永远显示"有未保存的修改"（实测踩到）。统一按"该字段在配置里的语义类型"收口。
  const db = set.GuiConfig.DBConf;
  return {
    PageEncoding: set.PageEncoding,
    ScanConcurrency: String(set.ScanConcurrency ?? ''),
    GuiFont: set.GuiFont,
    PacketFont: set.PacketFont,
    SecTestProxyAddress: set.SecTestProxyAddress,
    SkipScanDomainIP: set.SkipScanDomainIP,
    HostsContent: set.HostsContent,
    ScanningRange: set.ScanningRange,
    SetDNS: set.SetDNS,
    AllowSourceIPs: [...(set.AllowSourceIPs || [])],
    DefaultCustomProtocolHeader: set.DefaultCustomProtocolHeader,
    DeveloperMode: !!set.DeveloperMode,
    IntranetDeploy: !!set.IntranetDeploy,
    PassiveSaveMaxDays: Number(set.GuiConfig.PassiveSaveMaxDays ?? 0),
    DBConf: { ...db, DatabasePort: Number(db?.DatabasePort ?? 0) },
    Rules: (set.DefMatchReplacementRules || []).map((r) => ({
      MatchRulesIde: r.MatchRulesIde,
      Type: r.Type,
      SpecifyUrl: r.SpecifyUrl,
      MatchRules: r.MatchRules,
      ReplaceContent: r.ReplaceContent,
      MatchRulesStatus: r.MatchRulesStatus,
      IsRegex: r.IsRegex,
    })),
    Domains: (set.DefDomainListBlackWhite || []).map((d) => ({
      BlackWhiteIde: d.BlackWhiteIde,
      Type: d.Type,
      BlackWhiteDomain: d.BlackWhiteDomain,
      isBlacklist: d.isBlacklist,
      BlackWhiteRemarks: d.BlackWhiteRemarks,
      isEnabled: d.isEnabled,
      IsRegex: d.IsRegex,
      editing: false,
    })),
    ScanNodePaths: scanNodePaths,
  };
}

/** 本地编辑捕获：除归一化配置外，另存**原始数组引用**，还原时才能保住行内编辑/勾选状态 */
interface LocalEditCapture {
  cfg: EditableConfig;
  rules: MatchReplacementRule[];
  domains: DomainItem[];
}

function captureLocalEdits(): LocalEditCapture {
  return {
    cfg: collectEditableConfig(),
    rules: toRaw(set.DefMatchReplacementRules) || [],
    domains: toRaw(set.DefDomainListBlackWhite) || [],
  };
}

/**
 * applyEditableConfig 把快照写回响应式状态（「撤销修改」与「下发时保护本地填写」共用）。
 *
 * transient：本地原始数组。提供时按标识**就地合并**（保住 checked / editing 等瞬时状态；
 * 远端新增的条目照常追加），不提供时按快照重建。
 */
function applyEditableConfig(cfg: EditableConfig, transient?: LocalEditCapture): void {
  set.PageEncoding = cfg.PageEncoding;
  set.ScanConcurrency = cfg.ScanConcurrency;
  set.GuiFont = cfg.GuiFont;
  set.PacketFont = cfg.PacketFont;
  set.SecTestProxyAddress = cfg.SecTestProxyAddress;
  set.SkipScanDomainIP = cfg.SkipScanDomainIP;
  set.HostsContent = cfg.HostsContent;
  set.ScanningRange = cfg.ScanningRange;
  set.SetDNS = cfg.SetDNS;
  set.AllowSourceIPs = [...cfg.AllowSourceIPs];
  set.DefaultCustomProtocolHeader = cfg.DefaultCustomProtocolHeader;
  set.DeveloperMode = cfg.DeveloperMode;
  set.IntranetDeploy = cfg.IntranetDeploy;
  set.GuiConfig.PassiveSaveMaxDays = cfg.PassiveSaveMaxDays;
  set.GuiConfig.DBConf = { ...cfg.DBConf };
  // 运行模式/控制器地址**不在此还原**：它们是本机设置、改动即落盘（见 EditableConfig 注释）

  const ruleById = new Map((transient?.rules || []).map((r) => [r.MatchRulesIde, r]));
  set.DefMatchReplacementRules = cfg.Rules.map((r) => {
    const exist = ruleById.get(r.MatchRulesIde);
    if (exist) { Object.assign(exist, r); return exist; }
    return { ...r } as MatchReplacementRule;
  });
  const domainById = new Map((transient?.domains || []).map((d) => [d.BlackWhiteIde, d]));
  set.DefDomainListBlackWhite = cfg.Domains.map((d) => {
    const exist = domainById.get(d.BlackWhiteIde);
    if (exist) { Object.assign(exist, d); return exist; }
    return { ...d } as DomainItem;
  });

  // 节点数组是**下发的整份新对象**，外部工具路径按 UUID 贴回新条目
  for (const n of (set.GuiConfig.ScanNodeArr || [])) {
    const p = cfg.ScanNodePaths[n.NodeUUID];
    if (p) { n.JavaPath = p.java; n.PythonPath = p.python; }
  }
}

// 控制器最近一次下发的"可编辑配置"基线（既用来判"有没有未保存修改"，也供「撤销修改」还原）
const remoteSnapshot = ref<string>('');
const remoteConfig = shallowRef<EditableConfig | null>(null);
/**
 * 本端 config.yaml 的运行模式/控制器地址（2026-11-02 引入，2026-11-10 改为**唯一真值**）。
 *
 * 这两项是**本机设置**：GUI 启动时控制器还没连上就要知道拉不拉起三端、连哪台控制器；
 * 而且分布式模式下用户可能已经把控制器结束了（根本连不上）—— 需要它就能保存成功。
 * 因此它**不再提交给控制器、也不再被控制器下发覆盖**（见 applyRemoteConfig 的注释）。
 */
const localRuntime = ref<BootstrapSingleModeConfig | null>(null);
/** 注册口令（2026-11-02，分布式注册用）：**只在本端 config.yaml 与界面之间流转**，
 *  不随 setGuiConfig 提交给控制器（控制器的 SingleModeConfig 没有这个字段） */
const registerToken = ref('');
const registering = ref(false);
/** 运行模式切换在途（单机模式要拉起本机控制器并重新注册，最长约 40s），期间禁用单选与注册 */
const switchingMode = ref(false);
/**
 * "已选分布式但还没切成功"（2026-11-10）。
 *
 * 切分布式必须先用口令换证书，没有口令就切不过去。此时**不能把单选回退成单机** ——
 * 回退会让注册口令输入框（`v-if="RunMode === 'distributed'"`）也一起消失，用户再也没有
 * 入口填口令 = 永远切不过去。故失败后保留界面选择并置位本标记，由「注册到控制器」完成切换。
 */
const pendingDistributed = ref(false);
/**
 * TCP 是否已连上控制器。
 *
 * 用途：决定"保存配置时要不要顺带提交附属配置（API 服务配置）"。未连接时提交只会干等
 * 5s 超时并抛出一条指向"控制器版本过旧"的误导性错误 —— 真机事故见 saveNodeConfig 注释。
 * 初始 false（多数场景下设置页挂载早于建连）；订阅时会回放最后一次状态缓存。
 */
const tcpOnline = ref(false);
// 组件初始（出厂默认）快照：控制器**还没下发过**任何配置时用它当基线 ——
// 否则"控制器没连上、用户改了设置"会显示成"已与控制器同步"，让人误以为已保存。
const initialEditableConfig = collectEditableConfig();
const initialEditableSnapshot = JSON.stringify(initialEditableConfig);
const editableSnapshot = computed<string>(() => JSON.stringify(collectEditableConfig()));
/** 是否有未保存修改：与基线（控制器最近一次下发值；还没下发过则用出厂默认值）不一致即为"有" */
const hasUnsavedChanges = computed<boolean>(() => {
  const base = remoteSnapshot.value !== '' ? remoteSnapshot.value : initialEditableSnapshot;
  return editableSnapshot.value !== base;
});

/** markSynced 把当前界面值记为"与控制器一致"（保存成功后 / 全量应用下发后调用） */
function markSynced(): void {
  const cfg = collectEditableConfig();
  remoteConfig.value = cfg;
  remoteSnapshot.value = JSON.stringify(cfg);
}

/**
 * applyLocalRuntimeConfig 用本端 config.yaml 渲染运行模式/控制器地址。
 *
 * 2026-11-10 起这是**权威值**：控制器不再下发这两项，所以渲染层只在两处改它 ——
 * ① 挂载时读一次本机配置；② 用户改单选/点注册（走 componentsApplyRunMode，主进程落盘）。
 */
function applyLocalRuntimeConfig(): void {
  const local = localRuntime.value;
  if (!local) return;
  set.SingleModeConfig.RunMode = local.RunMode;
  set.SingleModeConfig.ControllerConnectionIP = local.ControllerConnectionIP;
  set.SingleModeConfig.ControllerConnectionPort = local.ControllerConnectionPort;
}

/** 重新读一次本机运行模式配置并校正界面（切换失败/外部改动后用实际落盘值回显） */
async function refreshLocalRuntimeConfig(): Promise<void> {
  try {
    const local = await window.api?.componentsGetRuntimeConfig?.();
    if (!local) return;
    localRuntime.value = normalizeSingleModeConfig(local);
    // 注册口令回显：**只在已经是分布式时**回显。单机模式下 config.TcpSec.EnrollToken 存的是
    // 本机控制器自举出来的令牌（tss1_…），把它填进"远程控制器注册口令"框只会让用户拿它去注册
    // 必然 403 的控制器 —— 看起来像"口令明明填了却注册失败"。
    if (typeof local.enrollToken === 'string' && local.runMode === 'distributed') {
      registerToken.value = local.enrollToken;
    }
    // 选了分布式但还没切成功时不要用落盘值回显：单选必须先留在"分布式"，
    // 否则下面的注册口令输入框会跟着消失（用户再没有入口完成切换）
    if (pendingDistributed.value) return;
    applyLocalRuntimeConfig();
  } catch (e) {
    console.error('[设置菜单] 读取本端运行模式配置失败:', e);
  }
}

/** 切换失败的 code → 面向用户的文案键（message 非空时拼在后面） */
function runModeFailText(r: { code: string; message: string }): string {
  const map: Record<string, string> = {
    mode: 'ScanSetting.Page.RunModeFailMode',
    address: 'ScanSetting.Page.RunModeFailAddress',
    token: 'ScanSetting.Register.TokenInvalid',
    busy: 'ScanSetting.Page.RunModeFailBusy',
    skip: 'ScanSetting.Page.RunModeFailSkip',
    quitting: 'ScanSetting.Page.RunModeFailQuitting',
    'not-ready': 'ScanSetting.Register.NotReady',
    'start-failed': 'ScanSetting.Page.RunModeFailStart',
    'no-token': 'ScanSetting.Page.RunModeFailNoToken',
  };
  const key = map[r.code] || 'ScanSetting.Page.RunModeFail';
  return t(key) + (r.message ? `（${r.message}）` : '');
}

/**
 * applyRunModeNow 应用当前单选值：**立即生效**（主进程落盘 + 启停本机三端 + 换证书 + 重连）。
 *
 * 为什么不再走「保存配置」：单机/分布式决定的是"本机三端跑不跑、连哪台控制器"，
 * 而"保存配置"要走控制器 —— 用户从分布式切回单机时控制器往往已经结束，保存必然超时，
 * 用户看到的就是"我选了单机，它报 API 服务配置保存失败，还什么都没变"。
 */
async function applyRunModeNow(): Promise<void> {
  if (switchingMode.value) return;
  const mode = set.SingleModeConfig.RunMode === 'distributed' ? 'distributed' : 'single';
  const ip = String(set.SingleModeConfig.ControllerConnectionIP || '').trim();
  const port = Number(set.SingleModeConfig.ControllerConnectionPort || 0);
  const token = String(registerToken.value || '').trim();
  // 用户改回单机 = 放弃"待完成分布式"，先把 pending 清掉（否则回显会被它挡住）
  if (mode === 'single') pendingDistributed.value = false;
  // 切分布式=换个控制器，要用口令换证书。**口令可以留空**（2026-11-10）：控制器开了
  // 「免注册口令注册」窗口时，凭 IP+端口就能换证书。留空只会影响"提醒"，不阻断尝试 ——
  // 拦在本机会让用户看到"我什么都没填就被拒绝了"，而真正该判定的是控制器。
  if (mode === 'distributed' && token === '') {
    tip(t('ScanSetting.Register.PasswordlessTip'));
  }
  // 非空但格式显然不对 = 手写错了，没必要真发一次请求
  if (mode === 'distributed' && token !== '' && (!token.startsWith('tss1_') || token.length < 13)) {
    pendingDistributed.value = true;
    tip(t('ScanSetting.Register.TokenInvalid'));
    return;
  }
  switchingMode.value = true;
  tip(t('ScanSetting.Page.RunModeSwitching'));
  try {
    const r = await window.api?.componentsApplyRunMode?.({ mode, ip, port, token });
    if (!r) {
      tip(t('ScanSetting.Page.RunModeFailNotReady'));
      return;
    }
    if (r.ok) {
      pendingDistributed.value = false;
      if (mode === 'single') tip(t('ScanSetting.Page.RunModeSwitchedSingle'));
      else tip(t('ScanSetting.Page.RunModeSwitchedDistributed', { addr: `${ip}:${port}` }));
      return;
    }
    // 切分布式失败（口令错/连不上目标控制器）→ 保留界面上的"分布式"与口令框，等用户修正
    if (mode === 'distributed') pendingDistributed.value = true;
    tip(t('ScanSetting.Page.RunModeSwitchFailed') + runModeFailText(r));
  } catch (e: any) {
    if (mode === 'distributed') pendingDistributed.value = true;
    tip(t('ScanSetting.Page.RunModeSwitchFailed') + (e?.message || String(e)));
  } finally {
    switchingMode.value = false;
    // 按**实际落盘值**回显：切单机失败（如三端起不来）时界面不能停在单机。
    // pendingDistributed 时 refresh 内部会跳过回显（见其注释）。
    await refreshLocalRuntimeConfig();
  }
}

/**
 * saveControllerAddr 控制器地址改动即时落盘（本机设置，不依赖控制器）。
 *
 * 只改地址不换证书：真正连上新控制器还需要注册口令（见「注册到控制器」），
 * 所以这里只保证"填的值不会丢"，并明确告知生效方式。
 */
function saveControllerAddr(): void {
  const cfg = normalizeSingleModeConfig(set.SingleModeConfig);
  const ok = window.api?.componentsSetControllerConn?.({
    ip: cfg.ControllerConnectionIP,
    port: cfg.ControllerConnectionPort,
  });
  void Promise.resolve(ok).then((saved) => {
    // false = 地址非法（归一化后为空/端口越界），必须提示，否则用户以为存上了
    if (saved === false) tip(t('ScanSetting.Page.RunModeFailAddress'));
    else tip(t('ScanSetting.Page.ControllerAddrSaved'));
  });
}

/**
 * registerToController 分布式模式下「注册到控制器」（2026-11-02）：不需要命令行。
 *
 * 与"切到分布式"完全是同一套动作（落盘 + 换证书 + 停本机三端 + 重连），所以直接复用
 * apply-run-mode：主进程 applyRuntimeMode 负责全套，这里只做前置校验与结果展示。
 */
async function registerToController(): Promise<void> {
  const ip = String(set.SingleModeConfig.ControllerConnectionIP || '').trim();
  const port = Number(set.SingleModeConfig.ControllerConnectionPort || 0);
  const token = String(registerToken.value || '').trim();
  if (!ip || !Number.isInteger(port) || port < 1 || port > 65535) {
    tip(t('ScanSetting.Register.AddressInvalid'));
    return;
  }
  // 与主进程 enrollToken.ts 同口径：tss1_ 前缀 + 至少 8 位随机体（真正的有效性由控制器判定）。
  // **留空是合法的**（2026-11-10）：控制器开了「免注册口令注册」窗口时凭 IP+端口即可注册。
  if (token !== '' && (!token.startsWith('tss1_') || token.length < 13)) {
    tip(t('ScanSetting.Register.TokenInvalid'));
    return;
  }
  registering.value = true;
  switchingMode.value = true;
  try {
    const r = await window.api?.componentsApplyRunMode?.({ mode: 'distributed', ip, port, token });
    if (!r) {
      tip(t('ScanSetting.Register.NotReady'));
      return;
    }
    if (r.ok) {
      set.SingleModeConfig.RunMode = 'distributed';
      pendingDistributed.value = false;
      tip(t('ScanSetting.Register.Success'));
      return;
    }
    if (r.code === 'token') tip(t('ScanSetting.Register.TokenInvalid'));
    else if (r.code === 'address') tip(t('ScanSetting.Register.AddressInvalid'));
    else if (r.code === 'not-ready') tip(t('ScanSetting.Register.NotReady'));
    else tip(t('ScanSetting.Register.Failed') + (r.message || ''));
  } catch (e: any) {
    tip(t('ScanSetting.Register.Failed') + (e?.message || String(e)));
  } finally {
    registering.value = false;
    switchingMode.value = false;
    await refreshLocalRuntimeConfig();
  }
}

/**
 * resetNodeConfig 「撤销修改」：把界面还原成控制器当前已保存的配置（丢弃本地未保存的改动）。
 *
 * 原来这里只 `alert("节点配置已重置")` —— 弹个提示但**什么都不做**，
 * 用户以为清掉了、实际还留着脏值，下一次下发又"变回来"，是典型的静默失效。
 */
async function resetNodeConfig(): Promise<void> {
  if (!hasUnsavedChanges.value) return;
  const confirmed = await $alert.confirm(
      t('common.confirmDelete'),
      t('ScanSetting.Confirm.RevertChanges'),
      { type: 'warning', confirmText: t('ScanSetting.Page.RevertChanges') }
  );
  if (!confirmed) return;
  // 基线：控制器最近一次下发的值；还没下发过（未连接）则回到本端镜像（不能用出厂默认，
  // 否则"撤销"会把用户上次保存的分布式选择一并冲掉）
  // 基线：控制器最近一次下发的值；还没下发过（未连接）则回到出厂默认。
  // 运行模式/控制器地址不参与撤销：它们是本机设置、改动即落盘，没有"未保存"这一说。
  applyEditableConfig(remoteConfig.value ?? initialEditableConfig);
  applyLocalSideEffects();
  Log(t('ScanSetting.Page.RevertDone'), '', 1);
}

/** applyLocalSideEffects 重放"改配置后的本地副作用"（保护本地填写/撤销修改后必须补一遍） */
function applyLocalSideEffects(): void {
  updateFont(set.GuiFont);
  updatePacketFont(set.PacketFont);
  setPageEncoding(set.PageEncoding);
  void window.api?.componentsSetIntranetDeploy?.(set.IntranetDeploy);
  applyDeveloperMode();
}

// 「控制器配置已更新，但已为你保留本地未保存的修改」提示节流（节点心跳会周期性触发下发，
// 不节流会在底部状态栏刷屏）
let lastProtectedTipAt = 0;
function tipUnsavedProtected(): void {
  const now = Date.now();
  if (now - lastProtectedTipAt < 30000) return;
  lastProtectedTipAt = now;
  tip(t('ScanSetting.Page.UnsavedProtected'));
}

/** effectiveToolPath 外部工具路径的**当前生效值** = 显式配置优先，未配置则用节点自动探测值 */
function effectiveToolPath(node: any, kind: 'java' | 'python'): string {
  if (!node) return '-';
  const explicit = kind === 'java' ? node.JavaPath : node.PythonPath;
  const detected = kind === 'java' ? node.JavaPathDetected : node.PythonPathDetected;
  return String(explicit || detected || '') || '-';
}

/** detectedPathText 探测值说明文案（输入框下方小字） */
function detectedPathText(tool: 'java' | 'python'): string {
  const node: any = selectedEngine.value;
  const detected = tool === 'java' ? node?.JavaPathDetected : node?.PythonPathDetected;
  if (detected) return t('ScanSetting.Hint.DetectedPath', { path: detected });
  return t('ScanSetting.Hint.DetectedPathNone', { tool });
}

/** useDetectedPath 把节点探测到的路径填入输入框（用户可再手动改；保存后成为显式配置） */
function useDetectedPath(tool: 'java' | 'python'): void {
  const node: any = selectedEngine.value;
  if (!node) return;
  const detected = tool === 'java' ? node.JavaPathDetected : node.PythonPathDetected;
  if (!detected) return;
  if (tool === 'java') node.JavaPath = detected;
  else node.PythonPath = detected;
}

//收到默认配置设置json数据,解析并更新菜单
//
// 2026-10-19：本函数改为"本地有未保存修改就先保护再应用"的外层包装，
// 实际赋值逻辑仍在 applyRemoteConfig（原 TcpSetDataJson 的实现，逐字保留）。
function TcpSetDataJson(jsonData: Record<string, unknown>): void {
  const protectedEdits = hasUnsavedChanges.value ? captureLocalEdits() : null;
  applyRemoteConfig(jsonData);
  if (protectedEdits) {
    restoreLocalEdits(protectedEdits);
    tipUnsavedProtected();
    return;
  }
  markSynced();
}

/** restoreLocalEdits 把下发前捕获的本地填写贴回界面，并重放本地副作用 */
function restoreLocalEdits(cap: LocalEditCapture): void {
  applyEditableConfig(cap.cfg, cap);
  applyLocalSideEffects();
}

// applyRemoteConfig 应用控制器下发的整份 GUI 配置（原 TcpSetDataJson 实现）
function applyRemoteConfig(jsonData: Record<string, unknown>): void {
  const conf = jsonData.UUIDConf as Record<string, unknown> | undefined;

  // 运行模式/控制器地址（2026-11-10 口径变更）：**控制器下发不再参与**。
  //
  // 为什么彻底不采用控制器值：这两项决定的是"本机三端跑不跑、连哪台控制器"，只有本机
  // 说得清。历史上以控制器为准带出过两个真实故障：
  //   ① 用户在界面上切回单机 → 本机已落盘 single，但同一台控制器的旧值还是 distributed，
  //      下一次下发/重连又被改回分布式（= "我选的根本不生效"）；
  //   ② 分布式切回单机时控制器往往已经结束，保存动作直接超时，用户连保存都保存不上。
  // 现在只以本机 config.yaml 为准（见 applyLocalRuntimeConfig / applyRunModeNow）。
  set.HostsContent = (conf?.HostsContent as string) ?? '127.0.0.1 localhost';
  set.ScanningRange = (conf?.ScanningRange as string) ?? '192.168.0.1/24';
  set.SetDNS = (conf?.SetDNS as string) ?? '';
  set.DefDomainListBlackWhite = []; //清空掉原来有的内容
  if (conf?.DefDomainListBlackWhite && Array.isArray(conf.DefDomainListBlackWhite)) { //黑白名单域名数组
    set.DefDomainListBlackWhite = conf.DefDomainListBlackWhite as DomainItem[];
  }

  set.AllowSourceIPs = []; //清空掉原来有的内容
  if (conf?.AllowSourceIPs && Array.isArray(conf.AllowSourceIPs)) { //白名单访问IP地址
    set.AllowSourceIPs = conf.AllowSourceIPs as string[];
  }

  if (conf?.DefMatchReplacementRules && Array.isArray(conf.DefMatchReplacementRules)) { //默认匹配规则数组
    set.DefMatchReplacementRules = conf.DefMatchReplacementRules as MatchReplacementRule[];
  }

  // 开发者模式（2026-10-09）：默认值要读"本机是否显式设置过" + "是否开发态"，都是异步的，
  // 而本函数是同步的 —— 所以先把配置里的值放进来（保证界面不空），随即交给
  // applyDeveloperModeDefault 校正默认值并同步副作用（F12 / 三端日志级别）。
  set.DeveloperMode = (conf?.DeveloperMode as boolean) ?? false;
  void applyDeveloperModeDefault(conf?.DeveloperMode as boolean | undefined);

  // 部署模式（2026-10-19）：控制器启动时从全局键 ctl.intranetDeploy 装载，随 GetSetConfig 回显。
  // 保存仍然走整份 set 的 setGuiConfig 提交，控制器侧保存后**立即**热生效（见 PlatformGate.go）。
  set.IntranetDeploy = (conf?.IntranetDeploy as boolean) ?? false;
  // 同步镜像到本端 config.yaml：GUI 主进程的升级检查与三端一致性核对**下一次启动**要按它
  // 决定是否注册（内网部署下不注册，否则重启 GUI 后仍会周期性访问用户中心）
  void window.api?.componentsSetIntranetDeploy?.(set.IntranetDeploy);

  set.DefaultCustomProtocolHeader = (conf?.DefaultCustomProtocolHeader as string) ?? '';

  const guiConf = conf?.GuiConfig as Record<string, unknown> | undefined;
  set.GuiConfig.DBConf = (guiConf?.DBConf as DBConf) ?? {
    DatabaseType: 'sqlite',
    Host: '127.0.0.1',
    DatabaseName: '',
    DatabasePassword: '',
    DatabasePort: 5432,
    DatabaseUsername: '',
    Options: 'sslmode=disable',
  };

  // 2026-12-22：正在行内改名的节点跨 GetSetConfig 下发保留编辑态（editing/已输入名称/原名）。
  // 控制器会在节点注册、AI 心跳等时机推送整份配置；直接替换数组会把 editing 丢掉，
  // 用户看到的就是"编辑框突然不见了"（中文输入法下按回车/空格时尤其容易被误认为按键导致）。
  const editingNodes = new Map<string, { NodeName: string; originalName?: string }>();
  for (const n of (set.GuiConfig.ScanNodeArr || [])) {
    if (n.editing) editingNodes.set(n.NodeUUID, { NodeName: n.NodeName, originalName: n.originalName });
  }

  set.GuiConfig.ScanNodeArr = Array.isArray(guiConf?.ScanNodeArr)
      ? (guiConf!.ScanNodeArr as ScanNode[])
      : []; //扫描节点引擎

  for (const n of set.GuiConfig.ScanNodeArr) {
    const edit = editingNodes.get(n.NodeUUID);
    if (edit) {
      n.editing = true;
      n.originalName = edit.originalName;
      n.NodeName = edit.NodeName;
    }
  }

  set.GuiConfig.AiAgentArr = Array.isArray(guiConf?.AiAgentArr)
      ? (guiConf!.AiAgentArr as ScanNode[])
      : []; //AI 引擎节点（AiAgent，Source=3，含心跳负载字段）

  set.GuiConfig.TcpKey = (guiConf?.TcpKey as string) ?? '';
  set.GuiConfig.PassiveSaveMaxDays = (guiConf?.PassiveSaveMaxDays as number) ?? 7;

  /*  set.GuiConfig.DbConnectionResult.Success = jsonData.UUIDConf?.GuiConfig?.DbConnectionResult?.Success ?? false;
    set.GuiConfig.DbConnectionResult.Message = jsonData.UUIDConf?.GuiConfig?.DbConnectionResult?.Message ?? '';*/
  set.GuiFont = (conf?.GuiFont as string) ?? '';
  updateFont(set.GuiFont); //更新界面显示字体

  set.PacketFont = (conf?.PacketFont as string) ?? '';
  set.PageEncoding = (conf?.PageEncoding as string) ?? 'Auto';
  // 2026-09-10：控制器配置为持久化真值——装载时同步全局编码 store（立即生效用）
  setPageEncoding(set.PageEncoding);
  set.ScanConcurrency = (conf?.ScanConcurrency as string) ?? ''; //扫描并发量
  set.SecTestProxyAddress = (conf?.SecTestProxyAddress as string) ?? ''; //安全测试代理地址
  set.SkipScanDomainIP = (conf?.SkipScanDomainIP as string) ?? ''; //跳过扫描域名或IP

  //编码转换，默认支持这些默认编码来展示数据包
  /*set.WebEncodings = [
    "Auto",
    "UTF-8",
    ...
  ];*/

  if (set.GuiConfig.TcpKey && set.GuiConfig.TcpKey.length === 32) { //长度不是空的 且必须是32个字符的时候才写到配置文件
    setYaml('config.TcpKey', set.GuiConfig.TcpKey);
  }
  console.log("[设置功能]初始化设置数据完成!-==============");
}

// 右键引擎节点右键菜单业务逻辑处理（2026-09-06 全部实现：此前仅 console.log 占位）
const handleAction = async (type: string): Promise<void> => {
  const node = contextMenu.activeNode;
  const nodeType = contextMenu.activeNodeType;
  closeContextMenu();
  // 刷新不依赖具体节点（空白区域右键也可用），必须在 node 判空之前处理
  if (type === 'refreshNodes') {
    refreshNodeList();
    return;
  }
  if (!node) return;

  switch (type) {
    case 'viewNodeDetail': // 查看节点详情（纯前端展示）
      nodeDetail.node = node;
      nodeDetail.nodeType = nodeType;
      nodeDetail.show = true;
      break;
    case 'restartNodeEngine': // 重启节点引擎（控制器 RestartNode → 节点 ctrlRestartNode）
      if (nodeType === 'ai') {
        await restartAgent(node);
      } else {
        await restartEngine(node);
      }
      break;
    case 'toggleNodeAvailable': // 停用/恢复节点（控制器 SetNodeState → 节点 ctrlSetAvailable）
      await toggleEngineAvailable(node, nodeType);
      break;
    case 'exitNodeProcess': // 退出进程（控制器 ExitNode → 节点 ctrlExitNode，进程退出需手动重启）
      await exitNodeProcess(node, nodeType);
      break;
    case 'revokeNodeCert': // 吊销节点证书（控制器 RevokeNodeCert → 吊销名单 + 立即断开在线连接）
      revokeNodeCert(contextMenu.activeNode)
      break
    case 'clearNodeHosts': // 清空节点 Hosts（控制器 ClearNodeHosts → 节点应用默认 Hosts）
      await clearNodeHosts(node);
      break;
    case 'restoreNodeDNS': // 恢复节点 DNS 配置（控制器 RestoreNodeDNS → 节点应用默认 DNS）
      await restoreNodeDNS(node);
      break;
    default:
      break;
  }
};

// 2026-09-06：退出节点进程（控制器 ExitNode → 节点 ctrlExitNode → os.Exit）
// 注意：进程退出后需手动重新启动该节点（重启功能是拉起新进程后旧进程退出，退出功能是直接终止）
async function exitNodeProcess(node: ScanNode, nodeType: 'scan' | 'ai'): Promise<void> {
  const confirmed = await $alert.confirm(
    t('ScanSetting.Page.ExitProcess'),
    t('ScanSetting.Confirm.ExitNode', { name: node.NodeName }),
    { type: 'error', confirmText: t('ScanSetting.Page.ExitProcess') }
  );
  if (!confirmed) return;
  window.api?.TcpSend('MainGui', 'ExitNode', '', '',
    JSON.stringify({ CommandA: 'ExitNode', Data: { NodeUuid: node.NodeUUID, NodeType: nodeType } }))?.catch(() => {});
  $alert.info(t('ScanSetting.Page.ExitSent'), t('ScanSetting.Alert.NodeExiting', { name: node.NodeName }));
}

// 2026-09-06：清空节点 Hosts（恢复为控制器默认 Hosts 配置，节点侧 linuxMacWin.SetHosts 应用）
async function clearNodeHosts(node: ScanNode): Promise<void> {
  const confirmed = await $alert.confirm(
    t('ScanSetting.Page.ClearNodeHosts'),
    t('ScanSetting.Confirm.ClearNodeHosts', { name: node.NodeName }),
    { type: 'warning', confirmText: t('common.clear') }
  );
  if (!confirmed) return;
  window.api?.TcpSend('MainGui', 'ClearNodeHosts', '', '',
    JSON.stringify({ CommandA: 'ClearNodeHosts', Data: { NodeUuid: node.NodeUUID } }))?.catch(() => {});
  $alert.info(t('ScanSetting.Page.ClearSent'), t('ScanSetting.Alert.NodeHostsRestoring', { name: node.NodeName }));
}

// 2026-09-06：恢复节点 DNS 配置（恢复为控制器默认 DNS，节点侧 linuxMacWin.SetDNSServers 应用）
async function restoreNodeDNS(node: ScanNode): Promise<void> {
  const confirmed = await $alert.confirm(
    t('ScanSetting.Page.RestoreNodeDns'),
    t('ScanSetting.Confirm.RestoreNodeDns', { name: node.NodeName }),
    { type: 'warning', confirmText: t('common.restore') }
  );
  if (!confirmed) return;
  window.api?.TcpSend('MainGui', 'RestoreNodeDNS', '', '',
    JSON.stringify({ CommandA: 'RestoreNodeDNS', Data: { NodeUuid: node.NodeUUID } }))?.catch(() => {});
  $alert.info(t('ScanSetting.Page.RestoreCmdSent'), t('ScanSetting.Alert.NodeDnsRestoring', { name: node.NodeName }));
}

async function setYaml(keyPath: string, value: unknown): Promise<void> {
  try {
    // 调用 preload 暴露的 setYaml
    await window.api?.setYaml(keyPath, value);
  } catch (err) {
    Log(t('ScanSetting.Page.SetYamlFailed'), err, 1);
  }
}

//打开、关闭开发者模式（**用户点击开关**时触发）
function onDeveloperModeChange(): void {
  // 记住"用户已经显式设置过"（本机 config.yaml 标记，不入控制器）：
  // 默认值只在**从没设置过**时才由"是否开发态"决定，否则永远以用户的选择为准。
  void setYaml('DeveloperModeUserSet', true);
  applyDeveloperMode();
}

/** 开发者模式默认值校正 + 应用副作用（2026-10-09，配置加载后调用）。
 *
 *  默认值规则（用户要求）：
 *   · 开发态（`pnpm dev` / 未打包）→ 默认**打开**；
 *   · 打包态首次运行 → 默认**关闭**；
 *   · 用户在本机显式设置过（`DeveloperModeUserSet` 标记）→ 完全以保存值为准。
 *
 *  为什么需要"本机标记"：`conf.DeveloperMode` 是控制器按 GUI 身份持久化的值，控制器侧的
 *  缺省会**落成 false 并回传**，所以从这个值上根本分不出"用户选了关"和"从没设置过"——
 *  只靠它，开发态就永远默认关闭。
 */
async function applyDeveloperModeDefault(saved: boolean | undefined): Promise<void> {
  let userSet = false;
  let isDev = false;
  try {
    userSet = !!(await window.api?.getYaml?.('DeveloperModeUserSet', false));
    isDev = !!(await window.api?.isDevMode?.());
  } catch {
    // 读不到（预览态 / IPC 异常）：按"未设置过 + 非开发态"处理，至少不会误开 F12
  }
  set.DeveloperMode = userSet ? (saved ?? false) : isDev;
  applyDeveloperMode();
  // 2026-10-19：这个默认值修正发生在 applyRemoteConfig **之后**（异步读本机 yaml）。
  // 若不在这里重记基线，「未保存修改」判定会把"刚被修正过的 DeveloperMode"当成用户改动
  // —— 开发态（pnpm dev）下每次打开设置页都会显示"有未保存的修改"。
  markSynced();
}

/** 只做副作用：显示/关闭 F12 + 通知控制器切换三端日志级别。不记"用户已设置"标记。 */
function applyDeveloperMode(): void {
  // ① F12 调试窗口：开→弹出，关→关闭（主进程 IPC）
  window.api?.DeveloperMode(set.DeveloperMode);
  // ② 三端日志级别：打开 = debug 级日志实时推送到「日志 > 日志信息」。
  //    与「保存配置」两条路并存（这里管即时生效；保存时 setGuiConfig 再落一次盘，幂等）——
  //    否则用户会看到"开关已打开、日志信息里却一条 debug 都没有"，得先去点保存才生效。
  void window.api?.TcpSend('MainGui', 'SetDeveloperMode', '', '',
      JSON.stringify({ CommandA: 'SetDeveloperMode', Data: { Enable: set.DeveloperMode } }));
}

const serverResponseTcp = ref<string>(''); //收到TCP数据临时变量


// 初始化通信密钥
function initCommunicationKey(): void {
  if (!set.GuiConfig.TcpKey) {
    const chars = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789';
    let result = '';
    for (let i = 0; i < 32; i++) {
      result += chars.charAt(Math.floor(Math.random() * chars.length));
    }
    set.GuiConfig.TcpKey = result;
  }
}

// 页面加载时初始化
initCommunicationKey();

// ESC 键关闭模态框
function handleEscKey(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    if (othSet.showRuleModal) closeRuleModal();
  }
}

// ---- 匹配替换规则模态框 ----
function openAddRuleModal(): void {
  othSet.ruleModalMode = 'add';
  othSet.ruleModalTarget = null;
  othSet.ruleModalForm = {
    Type: 0,
    SpecifyUrl: '*',
    MatchRules: '',
    ReplaceContent: '',
    MatchRulesStatus: true,
    IsRegex: false,
  };
  othSet.showRuleModal = true;
}

function openEditRuleModal(rule: MatchReplacementRule): void {
  othSet.ruleModalMode = 'edit';
  othSet.ruleModalTarget = rule;
  othSet.ruleModalForm = {
    Type:             rule.Type,
    SpecifyUrl:       rule.SpecifyUrl       ?? '*',
    MatchRules:       rule.MatchRules       ?? '',
    ReplaceContent:   rule.ReplaceContent   ?? '',
    MatchRulesStatus: rule.MatchRulesStatus ?? true,
    IsRegex:          rule.IsRegex          ?? false,
  };
  othSet.showRuleModal = true;
}

// 生成指定长度的随机字符串（小写字母 + 数字）
function randomStr(len: number): string {
  const chars = 'abcdefghijklmnopqrstuvwxyz0123456789';
  let result = '';
  for (let i = 0; i < len; i++) {
    result += chars.charAt(Math.floor(Math.random() * chars.length));
  }
  return result;
}

// 生成目标格式
function generateId(): string {
  return `${randomStr(8)}-${randomStr(6)}-${randomStr(16)}`;
}

function confirmRuleModal(): void {
  const f = othSet.ruleModalForm;
  if (!f.MatchRules.trim()) {
    alert(t('ScanSetting.Page.MatchRuleRequired'));
    return;
  }
  if (othSet.ruleModalMode === 'add') {
    set.DefMatchReplacementRules.push({
      MatchRulesIde:    generateId(),
      Type:             f.Type,
      SpecifyUrl:       f.SpecifyUrl,
      MatchRules:       f.MatchRules,
      ReplaceContent:   f.ReplaceContent,
      MatchRulesStatus: f.MatchRulesStatus,
      IsRegex:          f.IsRegex,
      originalData:     {},
    });
  } else if (othSet.ruleModalTarget) {
    Object.assign(othSet.ruleModalTarget, {
      Type:             f.Type,
      SpecifyUrl:       f.SpecifyUrl,
      MatchRules:       f.MatchRules,
      ReplaceContent:   f.ReplaceContent,
      MatchRulesStatus: f.MatchRulesStatus,
      IsRegex:          f.IsRegex,
    });
  }
  othSet.showRuleModal = false;
}

function closeRuleModal(): void {
  othSet.showRuleModal = false;
}

// ===== 专项设置（2026-09-14）：代码审计引擎 + 依赖成分分析（SCA） =====
// 读取走整份 AI 配置（GetAiAgentConfig，与「AI 设置」弹窗同源，用于回显）；
// **保存走窄口径指令 SaveAiAuditSpecialConfig**——控制器只写这 5 个 ai.agent.audit* 键，
// 其余 ai.* 键不动，故无需"拉取完整配置→合并→提交"，也不会覆盖他人在 AI 设置弹窗里的改动。
const specialForm = ref<SpecialForm>(defaultSpecialForm());
const specialLoading = ref(false);
const specialSaving = ref(false);
const specialSaved = ref(false);
// specialLoaded：专项表单是否已从控制器读到过真实值。
//
// ⚠️ 为什么必须有这个守卫（2026-09-20，把保存并入「高级设置 > 保存配置」时引入的风险）：
//   专项设置现在**随高级设置的保存一起提交**，而用户完全可能**从没打开过**专项设置 tab ——
//   那时 specialForm 还是 defaultSpecialForm() 的默认值。若不判断"是否读到过"就回写，
//   一次「保存配置」就会把用户真实的专项配置**覆盖成默认值**（静默的数据损坏）。
//   故：没读到过 ⇒ 直接跳过回写，绝不拿默认值覆盖真实配置。
const specialLoaded = ref(false);

// fetchAiConfigAsync 拉取整份 AI 配置（带超时兜底，避免控制器无响应时按钮永久转圈）
function fetchAiConfigAsync(timeoutMs: number = 8000): Promise<any> {
  return new Promise((resolve) => {
    let done = false;
    const timer = setTimeout(() => {
      if (done) return;
      done = true;
      resolve(null);
    }, timeoutMs);
    fetchAiConfig((cfg: any) => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      resolve(cfg || null);
    });
  });
}

// loadSpecialConfig 拉取整份 AI 配置并填入专项表单（仅用于回显）
async function loadSpecialConfig(): Promise<void> {
  specialLoading.value = true;
  specialSaved.value = false;
  const cfg = await fetchAiConfigAsync();
  specialLoading.value = false;
  if (!cfg) {
    Log(t('ScanSetting.Page.SpecialLoadFailed'), '', 3);
    return;
  }
  specialForm.value = pickSpecialForm(cfg);
  // 标记"已读到真实值"：只有读到过才允许回写（见 specialLoaded 的说明）
  specialLoaded.value = true;
  // 离线库状态与表单同源刷新（2026-10-24）：状态行展示库规模/上次同步/错误
  refreshScaLibStatus();
}

// ===== SCA 离线库状态行（2026-10-24）=====
const scaLibStatus = ref<ScaOfflineStatus | null>(null);
const scaLibSyncing = ref(false);

const scaLibStatusText = computed<string>(() => {
  const st = scaLibStatus.value;
  if (!st) return t('ScanSetting.Page.ScaLibUnknown');
  if (st.syncing) {
    const prog = st.syncProgress ? `（${st.syncProgress}）` : '';
    return st.syncMode === 'full'
      ? t('ScanSetting.Page.ScaLibSyncingFull') + prog
      : t('ScanSetting.Page.ScaLibSyncing') + prog;
  }
  if (st.vulnCount <= 0 && !st.lastSyncAt) return t('ScanSetting.Page.ScaLibEmpty');
  let text = t('ScanSetting.Page.ScaLibSummary', { comps: st.compCount, vulns: st.vulnCount });
  if (st.lastSyncAt) text += ' · ' + t('ScanSetting.Page.ScaLibSyncedAt', { time: formatScaLibTime(st.lastSyncAt) });
  if (st.lastError) text += ' · ' + t('ScanSetting.Page.ScaLibError', { error: st.lastError });
  return text;
});

// formatScaLibTime RFC3339 → 本地可读时间（解析失败原样返回）
function formatScaLibTime(v: string): string {
  const d = new Date(v);
  if (isNaN(d.getTime())) return v;
  return d.toLocaleString();
}

// refreshScaLibStatus 读取控制器侧离线库状态（带超时兜底，避免控制器无响应时按钮卡死）。
// 同步进行中时自动跟轮（5s 一次直至完成）——全量同步数十分钟，进度实时可见。
function refreshScaLibStatus(): void {
  let done = false;
  const timer = setTimeout(() => {
    if (done) return;
    done = true;
    scaLibStatus.value = null;
    // 超时也要复位 syncing：否则「刷新/立即同步」按钮永久禁用（2026-10-25 用户报障）
    scaLibSyncing.value = false;
  }, 8000);
  getScaOfflineStatus((st) => {
    if (done) return;
    done = true;
    clearTimeout(timer);
    scaLibStatus.value = st;
    scaLibSyncing.value = !!st?.syncing;
    if (st?.syncing) setTimeout(() => refreshScaLibStatus(), 5000);
  });
}

// triggerScaLibSync 手动触发一次离线库同步（2026-10-25 起双模式）：
//   incr：每日增量——仅对扫描沉淀过的组件做 querybatch diff（轻量，日常用）；
//   full：全量重建——OSV 官方每生态 all.zip（GB 级下载，数十万条），点击前确认。
// 同步在控制器后台执行；随后轮询一次状态让 Syncing/SyncMode/SyncProgress 可见。
async function triggerScaLibSync(mode: 'incr' | 'full'): Promise<void> {
  if (scaLibSyncing.value) return;
  if (mode === 'full') {
    const ok = await $alert.confirm(t('ScanSetting.Page.ScaLibFullConfirmTitle'), t('ScanSetting.Page.ScaLibFullConfirmMsg'));
    if (!ok) return;
  }
  scaLibSyncing.value = true;
  triggerScaOfflineSync((ok, msg) => {
    if (!ok) {
      Log(t('ScanSetting.Page.ScaLibSyncFailed') + (msg || t('common.unknownError')), '', 3);
      scaLibSyncing.value = false;
      return;
    }
    Log(mode === 'full' ? t('ScanSetting.Page.ScaLibFullSyncTriggered') : t('ScanSetting.Page.ScaLibSyncTriggered'), '', 1);
    // 同步在后台跑，3 秒后拉一次状态让 Syncing 标记可见；结束后用户可点「刷新」看结果
    setTimeout(() => refreshScaLibStatus(), 3000);
  }, mode);
}

// persistSpecialConfig 校验 → 窄口径保存（控制器只写这几个键，无需合并整份配置）。
// 返回是否成功；未读取过（见 specialLoaded）时按"无需保存"处理并返回 true。
async function persistSpecialConfig(): Promise<boolean> {
  if (!specialLoaded.value) return true;
  const { form, errors } = normalizeSpecialForm(specialForm.value);
  if (errors.length > 0) {
    void $alert.error(t('common.invalidArgs'), errors.join('；'));
    return false;
  }
  specialForm.value = form;
  specialSaving.value = true;
  return new Promise<boolean>((resolve) => {
    saveAiAuditSpecial(specialPayload(form), (ok: boolean, msg: string, latest: any) => {
      specialSaving.value = false;
      if (!ok) {
        Log(t('ScanSetting.Page.SpecialSaveFailed') + (msg || t('common.unknownError')), '', 3);
        resolve(false);
        return;
      }
      specialSaved.value = true;
      // 以控制器回包的整份配置为准回显（归一化后的落盘值）
      if (latest) specialForm.value = pickSpecialForm(latest);
      // 离线库开关可能变化：回执后刷新库状态行（enabled 徽标与库规模）
      refreshScaLibStatus();
      resolve(true);
    });
  });
}

// 方法
function logSelectionFolderSwitching(tab: string): void {
  othSet.ScanLogActiveTab = tab;
  // 专项设置：每次进入都重新读取——该表单保存时要合并整份配置，
  // 缓存可能已被「AI 设置」弹窗或其他 GUI 改动过，实时取数避免把旧值写回。
  if (tab === 'SpecialSetting' && !specialSaving.value) {
    void loadSpecialConfig();
  }
}

//更新扫描并发量
function updateScanConcurrency(newFont: string): void {
  // 如果你用 @change="updateFont($event.target.value)"，就传入 newFont
  set.ScanConcurrency = newFont;
  emit('update:globalFont', set.ScanConcurrency);
}

//更新页面编码设置
function onEncodingChange(newEncoding: string): void {
  // 2026-09-10：页面编码立即生效（无需点「保存配置」）——
  // 1) 更新全局编码 store（localStorage 持久化），全 GUI 报文编辑框 watch 该值自动重新解码；
  setPageEncoding(newEncoding);
  // 2) 保留原有 eventBus 广播（NewWebTask 等既有消费方）
  eventBus.emit('update:encoding-changed', newEncoding);
  // 3) 立即持久化到控制器 GuiConfig（复用既有保存链路，跨 GUI/重启一致）
  //    silent=true：这是"只改了个编码"的隐式保存，不弹"保存成功"（失败照报）。
  void saveNodeConfig({ silent: true });
}

function updateFont(newFont: string): void {
  // 如果你用 @change="updateFont($event.target.value)"，就传入 newFont
  set.GuiFont = newFont;
  emit('update:globalFont', set.GuiFont);
}

function updatePacketFont(newFont: string): void {
  // 如果你用 @change="updateFont($event.target.value)"，就传入 newFont
  set.PacketFont = newFont;
  emit('update:globalFont', set.PacketFont);
}

// 辅助方法
function getCpuClass(cpu: number): string {
  if (cpu < 50) return 'bg-success';
  if (cpu < 80) return 'bg-warning';
  return 'bg-danger';
}

// 2026-09-05 节点管理：Available=false（停用）优先于在线状态显示「不可用」
function getStatusClass(status: string, available?: boolean): string {
  if (available === false) return 'bg-dark';
  switch (status) {
    case 'online':  return 'bg-success';
    case 'offline': return 'bg-secondary';
    case 'error':   return 'bg-danger';
    default:        return 'bg-secondary';
  }
}

function getStatusIcon(status: string, available?: boolean): string {
  if (available === false) return 'fas fa-ban';
  switch (status) {
    case 'online':  return 'fas fa-circle';
    case 'offline': return 'far fa-circle';
    case 'error':   return 'fas fa-exclamation-triangle';
    default:        return 'far fa-circle';
  }
}

function getStatusText(status: string, available?: boolean): string {
  if (available === false) return t('common.unavailable');
  switch (status) {
    case 'online':  return t('AiAgent.Page.Online');
    case 'offline': return t('AiAgent.Page.Offline');
    case 'error':   return t('Overview.Status.Error');
    default:        return t('common.unknown');
  }
}

// 编辑节点名称时的按键守卫（2026-12-22 用户反馈）：
// 用户使用中文输入法，回车/空格常用于选词与上屏，绝不能让它们触发保存或退出编辑。
// 这里只做冒泡拦截（不拦截输入法组词中的按键），真正的提交只走「保存」按钮。
function guardEngineEditKey(event: KeyboardEvent): void {
  if (event.isComposing || event.keyCode === 229) return;
  if (event.key === 'Enter' || event.key === ' ' || event.key === 'Spacebar') {
    event.stopPropagation();
    if (event.key === 'Enter') event.preventDefault();
  }
}

//修改节点名称
function editEngine(engine: ScanNode): void {
  engine.editing = true;
  engine.originalName = engine.NodeName;
}

function saveEngine(engine: ScanNode): void {
  engine.editing = false;
  engine.originalName = engine.NodeName;
  const data = JSON.stringify({ CommandA: 'modifyNode', Data: { nodeName: engine.NodeName } });
  window.api?.TcpSend('MainGui', "modifyNode", engine.NodeUUID, "", data);
}

function cancelEdit(engine: ScanNode): void {
  engine.editing = false;
  engine.NodeName = engine.originalName ?? engine.NodeName;
}

// 2026-09-05：点击 IP/名称复制到剪贴板（窄窗口文字省略时也可直接点击复制完整值）
async function copyText(text: string): Promise<void> {
  if (!text) return;
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
    } else {
      const ta = document.createElement('textarea');
      ta.value = text;
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      document.body.removeChild(ta);
    }
    $alert.success(t('common.copied'), text);
  } catch {
    $alert.error(t('common.copyFailed'), t('common.copyManually'));
  }
}

// 2026-09-05：停用/恢复节点（nodeType: scan=扫描节点 ai=AI 引擎节点）
// 停用后节点不再参与任务分配、不再主动请求任务扫描（节点侧拉取循环退出），
// 直到点击「恢复」；状态持久化在控制器（重启节点后仍保持）。
async function toggleEngineAvailable(node: ScanNode, nodeType: 'scan' | 'ai'): Promise<void> {
  const target = !(node.Available ?? true);
  const confirmed = await $alert.confirm(
    target ? t('ScanSetting.Page.RestoreNode') : t('ScanSetting.Page.DeactivateNode'),
    target
      ? t('ScanSetting.Confirm.RestoreNode', { name: node.NodeName })
      : t('ScanSetting.Confirm.DisableNode', { name: node.NodeName }),
    { type: target ? 'success' : 'error', confirmText: target ? t('common.restore') : t('common.deactivate') }
  );
  if (!confirmed) return;
  window.api?.TcpSend('MainGui', 'SetNodeState', '', '',
    JSON.stringify({ CommandA: 'SetNodeState', Data: { NodeUuid: node.NodeUUID, NodeType: nodeType, Available: target } }))?.catch(() => {});
  $alert.info(target ? t('ScanSetting.Page.RestoreSent') : t('ScanSetting.Page.DeactivateSent'), t('ScanSetting.Alert.NodeTogglingState', { name: node.NodeName }));
}

// 2026-09-05：软重启节点（控制器下发 ctrlRestartNode，节点断开 TCP 自动重连重注册）
async function restartEngine(engine: ScanNode): Promise<void> {
  const confirmed = await $alert.confirm(
    t('ScanSetting.Page.RestartEngine'),
    t('ScanSetting.Confirm.RestartEngineNode', { name: engine.NodeName }),
    { type: 'error', confirmText: t('common.restartNow') }
  );
  if (confirmed) {
    window.api?.TcpSend('MainGui', 'RestartNode', '', '',
      JSON.stringify({ CommandA: 'RestartNode', Data: { NodeUuid: engine.NodeUUID, NodeType: 'scan' } }))?.catch(() => {});
    $alert.info(t('ScanSetting.Page.RestartSent'), t('ScanSetting.Alert.NodeReconnecting', { name: engine.NodeName }));
  }
}

async function restartAgent(agent: ScanNode): Promise<void> {
  const confirmed = await $alert.confirm(
    t('ScanSetting.Page.RestartAiEngine'),
    t('ScanSetting.Confirm.RestartAiNode', { name: agent.NodeName }),
    { type: 'error', confirmText: t('common.restartNow') }
  );
  if (confirmed) {
    window.api?.TcpSend('MainGui', 'RestartNode', '', '',
      JSON.stringify({ CommandA: 'RestartNode', Data: { NodeUuid: agent.NodeUUID, NodeType: 'ai' } }))?.catch(() => {});
    $alert.info(t('ScanSetting.Page.RestartSent'), t('ScanSetting.Alert.NodeReconnecting', { name: agent.NodeName }));
  }
}

// 常用功能方法
function getFunctionPlaceholder(): string {
  switch (othSet.SelectedFunction) {
    case 'ping':       return t('ScanSetting.Ph.ExampleDomain');
    case 'telnet':     return t('ScanSetting.Ph.ExampleDomainPort');
    case 'udp':        return t('ScanSetting.Ph.ExampleUdp');
    case 'portscan':   return t('ScanSetting.Ph.ExamplePortScan');
    case 'nmap':       return t('ScanSetting.Ph.ExampleNmap');
    case 'curl':       return t('ScanSetting.Ph.ExampleUrl');
    case 'nslookup':   return t('ScanSetting.Ph.ExampleDomain');
    case 'traceroute': return t('ScanSetting.Ph.ExampleDomain');
    case 'netstat':    return t('ScanSetting.Ph.ExampleNetstat');
    default:           return t('ScanSetting.Page.SelectFunctionFirst');
  }
}

function executeFunction(): void {
  if (!othSet.SelectedEngineId || !othSet.SelectedFunction) return;

  // 2026-09-06：扫描节点与 AI 引擎节点（AiAgent）都支持常用功能网络诊断
  const engine = set.GuiConfig.ScanNodeArr.find((e) => e.NodeUUID === othSet.SelectedEngineId)
      || set.GuiConfig.AiAgentArr.find((e) => e.NodeUUID === othSet.SelectedEngineId);
  if (!engine) return;

  // 2026-09-06：执行超时兜底——10 秒起每 10 秒刷新「已等待 N 秒」提示，结果到达即清除。
  // 目标节点不在线/重启断连窗口内指令会丢失，此前永久「请耐心等待」无反馈。
  // nmap/traceroute 等最长 60s，超过 120s 视为异常停止刷新。
  if (functionResultTimer) clearInterval(functionResultTimer);
  const waitingText = `请耐心等待,正在执行命令: ${othSet.SelectedFunction} ${othSet.FunctionCommand}\n`;
  othSet.FunctionResult = waitingText;
  const t0 = Date.now();
  functionResultTimer = setInterval(() => {
    // 2026-09-06：结果已出现（被任一通道设置）时 interval 立即自停，绝不覆盖结果
    if (!othSet.FunctionResult || !String(othSet.FunctionResult).includes('请耐心等待')) {
      clearInterval(functionResultTimer!);
      functionResultTimer = null;
      return;
    }
    const secs = Math.round((Date.now() - t0) / 1000);
    if (secs > 120) {
      clearInterval(functionResultTimer!);
      functionResultTimer = null;
      return;
    }
    if (secs >= 10) {
      // 整句取键（含 {secs} 具名插值）：英文语序与中文不同，拼接式翻译必出中英混排
      othSet.FunctionResult = waitingText +
          t('ScanSetting.Alert.WaitingTooLong', { secs }) +
          t('ScanSetting.Page.NodeOfflineCommandHint');
    }
  }, 10000);

  console.log(`在引擎 ${engine.NodeName} 上执行 ${othSet.SelectedFunction}: ${othSet.FunctionCommand}`);
  // 在 Vue 组件的任意方法或 onMounted 里调用
  // 发送JSON对象
  const data = JSON.stringify({
    CommandA: 'excCommand',
    Data: { type: othSet.SelectedFunction, ipUrl: othSet.FunctionCommand },
  });
  othSet.resultCollapsed = false; // 执行时自动展开结果区（防止历史折叠状态吞掉结果）

  // 2026-09-06 修复：删除原 setTimeout(10ms) 重设「请耐心等待」——UDP closed 等快速回包
  // （ICMP 拒绝 ~1ms）会在 10ms 内先到并显示结果，延时写入会把结果覆盖回等待文案，
  // 且此时超时兜底定时器已被结果回调清除，表现为「永久停留在请耐心等待」。
  // 等待文案在上方发送前已设置过一次，无需延时重写。
  window.api?.TcpSend('MainGui', "excCommand", engine.NodeUUID, "", data);
}

// 2026-09-06：显示链路测试按钮——随机写入一条执行结果（与真实结果同路径：
// FunctionResult 响应式 + DOM 直写兜底 + 自动展开），用于排查「节点已回包但页面不显示」。
// 纯本地操作不经过节点：若本按钮内容能显示而真实结果不显示，问题在数据链路；
// 若本按钮内容也不显示，问题在组件渲染（dev 会话 HMR 状态异常时重启 GUI 即可恢复）。
const NL = String.fromCharCode(10)  // 换行（避免模板字面量里的转义在多轮改写中被吃掉）
function writeTestResult(): void {
  const rand = Math.random().toString(36).slice(2, 10).toUpperCase();
  const now = new Date().toLocaleString();
  const testData = t('ScanSetting.Debug.WriteHeader', { time: now }) + NL
      + t('ScanSetting.Debug.RandomContent', { rand, n: Math.floor(Math.random() * 100000) }) + NL
      + t('ScanSetting.Debug.SecondLine') + NL
      + t('ScanSetting.Page.DebugTcpHint');
  if (functionResultTimer) {
    clearInterval(functionResultTimer);
    functionResultTimer = null;
  }
  othSet.FunctionResult = nl2br(testData);
  othSet.resultCollapsed = false;
  writeResultToDom(testData);
  console.log('[设置菜单][测试写入] 已随机写入执行结果:', testData.slice(0, 60));
}

// 权限树相关方法
//匹配和替换规则数值对应实际文本
function typeText(type: number): string {
  const map: Record<number, string> = {
    0: t('common.requestHeaders'),
    1: t('common.requestBody'),
    2: t('common.paramName'),
    3: t('common.paramValue'),
    4: t('common.responseHeaders'),
    5: t('common.responseBody'),
    6: t('common.firstLineRequest'),
  };
  return map[type] || t('common.unknown');
}

function editRule(rule: MatchReplacementRule): void {
  rule.originalData = {
    MatchRules:       rule.MatchRules,
    ReplaceContent:   rule.ReplaceContent,
    MatchRulesStatus: rule.MatchRulesStatus,
    Type:             rule.Type,
    IsRegex:          rule.IsRegex,
  };
  rule.Editing = true;
}

function saveBlackWhiteDomain(domain: DomainItem): void {
  domain.editing = false;
  domain.originalData = {};
  console.log('保存黑白名单域名:', domain);
}

function saveRule(rule: MatchReplacementRule): void {
  rule.Editing = false;
  rule.originalData = {};
  console.log('保存规则:', rule);
}

//取消编辑 匹配和替换规则
function cancelEditRule(rule: MatchReplacementRule): void {
  if (rule.originalData) {
    rule.MatchRules       = rule.originalData.MatchRules       ?? rule.MatchRules;
    rule.ReplaceContent   = rule.originalData.ReplaceContent   ?? rule.ReplaceContent;
    rule.MatchRulesStatus = rule.originalData.MatchRulesStatus ?? rule.MatchRulesStatus;
    rule.Type             = rule.originalData.Type             ?? rule.Type;
    rule.IsRegex          = rule.originalData.IsRegex          ?? rule.IsRegex;
  }
  rule.Editing = false;
}

async function deleteRule(MatchRulesIde: string): Promise<void> {
  // 调用美化的确认弹窗
  const confirmed = await $alert.confirm(
      t('common.confirmDelete'),
      t('ScanSetting.Page.ConfirmDeleteRule'),
      { type: 'error', confirmText: t('common.deleteNow') }
  );

  if (confirmed) {
    // 执行删除逻辑
    set.DefMatchReplacementRules = set.DefMatchReplacementRules.filter(
        (r) => r.MatchRulesIde !== MatchRulesIde
    );
  }
}

// 域名管理方法
function addDomain(): void {
  const newD = set.newDomain;
  if (!newD.BlackWhiteDomain.trim()) {
    alert(t('ScanSetting.Page.DomainRequired'));
    return;
  }

  set.DefDomainListBlackWhite.push({
    BlackWhiteIde:      String(set.DefDomainListBlackWhite.length + 1),
    BlackWhiteDomain:   newD.BlackWhiteDomain,
    isBlacklist:        newD.isBlacklist,
    BlackWhiteRemarks:  newD.BlackWhiteRemarks,
    isEnabled:          newD.isEnabled,
    editing:            false,
  });

  // 重置输入框
  set.newDomain.BlackWhiteDomain = '';
  set.newDomain.isEnabled = true;
  set.newDomain.isBlacklist = true; // 默认为黑名单 白名单=false true=黑名单
  set.newDomain.BlackWhiteRemarks = '';
}

function editDomain(domain: DomainItem): void {
  domain.originalData = {
    BlackWhiteDomain:  domain.BlackWhiteDomain,
    isBlacklist:       domain.isBlacklist,
    BlackWhiteRemarks: domain.BlackWhiteRemarks,
  };
  domain.editing = true;
  console.log('编辑域名:', domain);
}

//取消编辑黑白名单域名数据
function cancelEditDomain(domain: DomainItem): void {
  if (domain.originalData) {
    domain.BlackWhiteDomain  = domain.originalData.BlackWhiteDomain  ?? domain.BlackWhiteDomain;
    domain.isBlacklist       = domain.originalData.isBlacklist       ?? domain.isBlacklist;
    domain.BlackWhiteRemarks = domain.originalData.BlackWhiteRemarks ?? domain.BlackWhiteRemarks;
  }
  domain.editing = false;
  domain.originalData = {};
}

async function deleteDomain(id: string): Promise<void> {
  // 调用美化的确认弹窗
  const confirmed = await $alert.confirm(
      t('common.confirmDelete'),
      t('ScanSetting.Page.ConfirmDeleteDomain'),
      { type: 'error', confirmText: t('common.deleteNow') }
  );

  if (confirmed) {
    // 执行删除逻辑
    set.DefDomainListBlackWhite = set.DefDomainListBlackWhite.filter(
        (d) => d.BlackWhiteIde !== id
    );
  }
}

// 节点配置相关方法
//
// 2026-10-09：`toggleKeyVisibility` / `generateNewKey` 随「通信密钥配置」卡片一并删除。
// 该卡片已无用途 —— 四端通信早已切到 mTLS（v2）证书认证，共享密钥只在 v1 回退链路上还存在，
// 而那条链路的值由主进程从本机 config.yaml 读取（`main.ts` 的 getYaml('config.TcpKey', ...)），
// 界面上改它既不影响 v2 通信、也不影响 v1 自动生成，属纯误导性配置项。

async function testDatabaseConnection(): Promise<void> {
  if (
      !set.GuiConfig.DBConf.Host ||
      !set.GuiConfig.DBConf.DatabasePort ||
      !set.GuiConfig.DBConf.DatabaseName
  ) {
    set.GuiConfig.DbConnectionResult = {
      Success: false,
      Message: t('ScanSetting.Page.DbInfoIncomplete'),
    };
    return;
  }

  const tcpPayload: TcpSendPayload = {
    CommandA: 'TestConnDB',
    Data: {
      DatabaseType:     set.GuiConfig.DBConf.DatabaseType,
      Host:             set.GuiConfig.DBConf.Host,
      DatabasePort:     set.GuiConfig.DBConf.DatabasePort,
      DatabaseName:     set.GuiConfig.DBConf.DatabaseName,
      DatabaseUsername: set.GuiConfig.DBConf.DatabaseUsername,
      Options:          set.GuiConfig.DBConf.Options,
      DatabasePassword: set.GuiConfig.DBConf.DatabasePassword,
    },
  };

  const ok = await window.api?.TcpSend("MainGui", "TestConnDB", "", "", JSON.stringify(tcpPayload));
  if (ok !== true) {
    setTimeout(() => {
      set.GuiConfig.DbConnectionResult = {
        Success: false,
        Message: t('ScanSetting.Page.TcpSendFailed'),
      };
    }, 1000);
  }

  set.GuiConfig.DbConnectionResult = null;
}

// saveNodeConfig 保存整份 GUI 配置（入口：页面顶部常驻操作栏的「保存配置」）。
//
// includeSpecial（2026-09-20 新增，用户要求）：勾选时**一并保存专项设置**，
// 即「专项设置 > 当前生效」不再自带保存按钮，统一由这一个保存入口提交。
//
// 为什么用参数而不是"永远一起保存"：本函数还会被 `onEncodingChange` 的**页面编码即时生效**
// 自动调用（用户只改了个编码，并没有要保存专项设置）。那种隐式路径下若也提交专项表单，
// 就会把用户没打算动的专项配置一起写回去 —— 显式按钮才带 includeSpecial。
//
// 返回值（2026-10-15 新增）：`true` = 已成功下发控制器；`false` = **未下发**（前置校验/落盘失败，
// 或 TCP 未就绪）。为什么必须返回并**逐路给出提示**：
//   原来本函数是 `Promise<void>` 且把 `TcpSend` 的布尔返回值丢弃 —— 而主进程 `TcpClient.send()`
//   在"未连接"时是**入队 + 返回 false**（不抛异常）。于是用户点「保存配置」后既没有成功提示、
//   也没有失败提示（配合 `Log()` 当时字段名错位，连"保存成功"那条也进不了日志）；
//   更糟的是 `persistSpecialConfig()` 失败时本函数**直接 return**，用户已清空的
//   「限定扫描范围」根本没被提交，下一次控制器广播 `GetSetConfig` 就把旧值刷回界面
//   —— 用户看到的现象正是"我清空了、一点保存，它又被还原了"。
//   现在：每一路的失败都有明确文案（底部状态栏 level 1 → 同时进「日志信息」），
//   显式保存时还会把"哪一路没成功"说清楚，不再有静默半保存。
async function saveNodeConfig(opts: { includeSpecial?: boolean; silent?: boolean } = {}): Promise<boolean> {
  // API 设置联动（2026-09-30，3.397）：保存配置时一并提交 API 服务配置
  // （启用/地址/域名/HTTP 开关/JWT 有效期；控制器收到后按需重启 API 服务）。
  // ApiAuthSetting 为 v-show 常驻挂载，ref 始终可用。
  //
  // 2026-11-10：**控制器未连接时不再提交**。此前无条件提交，连不上就会干等 5s 再抛
  // "控制器响应超时：可能是控制器版本过旧" —— 用户明明只是改了运行模式（本机设置），
  // 却收到一条指向"控制器过旧"的报错，误以为运行模式没保存。未连接时跳过，
  // 由下面的 setGuiConfig 那一路给出唯一的、准确的"未提交到控制器"提示。
  if (tcpOnline.value) {
    try {
      await apiAuthSettingRef.value?.saveSvcConfig?.();
    } catch (e) {
      // API 服务配置是**附属项**：失败只提示，不阻断主配置保存（两者是独立指令）
      Log(t('ScanSetting.ApiAuth.SaveFailed') + ((e as Error)?.message || String(e)), '', 1);
    }
  }
  // 专项设置先落盘：它与 GUI 配置是两个指令，先提交专项、再提交 GUI 配置，
  // 任一失败都不影响另一个已成功的部分（且失败会通过 Log 明确提示）。
  if (opts.includeSpecial) {
    const ok = await persistSpecialConfig();
    if (!ok) {
      // 校验/落盘失败：**不继续**提交 GUI 配置，避免"一半保存成功"的模糊状态。
      // 必须显式告知用户"本次什么都没保存"——否则用户以为自己清空的值已经生效。
      Log(t('ScanSetting.Page.SpecialSaveFailed') + t('ScanSetting.Page.SaveAborted'), '', 1);
      return false;
    }
  }
  TcpSend.CommandA = "setGuiConfig";
  // 运行模式/控制器地址**不提交给控制器**（2026-11-10）：这两项是 GUI 本机配置，
  // 由主进程在用户改动时独立落盘并立即生效（components:apply-run-mode）。
  // 控制器那份对 GUI 行为没有任何影响，留在载荷里只会带来"保存要连控制器"的假依赖。
  const payloadSet = { ...(toRaw(set) as Record<string, unknown>) };
  delete payloadSet.SingleModeConfig;
  TcpSend.Data = payloadSet;
  let jsonStr: string;
  try {
    jsonStr = JSON.stringify(TcpSend);
  } catch (e) {
    // 载荷里有无法序列化的值（历史脏值/循环引用/BigInt）：绝不能静默丢弃，
    // 否则用户点保存后毫无反应、而界面值也不会落盘（下一次广播即"还原"）。
    Log(t('ScanSetting.Page.SaveSerializeFailed') + ((e as Error)?.message || String(e)), '', 1);
    return false;
  }
  // 部署模式镜像落盘（2026-10-19）：下次 GUI 启动主进程据此决定是否注册
  // 升级检查与三端一致性核对（内网部署 → 不注册，不再访问用户中心）。
  // 控制器侧的出网门控不等重启：setGuiConfig 处理时**立即**生效（见 PlatformGate.go）。
  void window.api?.componentsSetIntranetDeploy?.(set.IntranetDeploy);
  // TcpSend 的返回值 = "是否已交给 TCP 通道"：主进程在未连接时**入队并返回 false**
  // （不抛异常），故必须显式判真，否则"看着点了保存、其实一帧都没发出去"。
  const sent = await window.api?.TcpSend("MainGui", "setGuiConfig", "", "", jsonStr); //请求更新配置
  if (sent !== true) {
    Log(t('ScanSetting.Page.TcpSendFailed'), '', 1);
    return false;
  }
  // 按节点提交外部工具环境（java/python 绝对路径，随「保存配置」一并下发）。
  // 2026-10-19 两处调整：
  //   ① 不再"两项都为空就跳过" —— 用户把路径**清空**并保存是合法操作（= 删除显式配置、
  //      节点回退到自动探测值），跳过的话界面上清掉了、控制器里还留着旧值；
  //   ② 提交**全部在线扫描节点**（此前只提交非空的），清空才能真的落下去。
  //      离线节点不在 ScanNodeArr 里，不会被动到。
  const envs = (set.GuiConfig.ScanNodeArr || [])
      .filter((e: any) => e.NodeUUID)
      .map((e: any) => ({
        nodeUuid: e.NodeUUID,
        javaPath: (e.JavaPath || '').trim(),
        pythonPath: (e.PythonPath || '').trim(),
      }));
  let envSaved = true;
  if (envs.length > 0) {
    const envPayload = { CommandA: 'SaveToolEnvByNode', Data: { envs } };
    const envSent = await window.api?.TcpSend('MainGui', 'SaveToolEnvByNode', '', '', JSON.stringify(envPayload));
    if (envSent !== true) {
      // 外部工具环境是**附属项**：主配置已保存成功，这里只提示该子项失败
      Log(t('ScanSetting.Page.EnvSaveFailed'), '', 1);
      envSaved = false;
    }
  }
  // 保存成功 → 把当前界面值记为"与控制器一致"（顶部操作栏的"有未保存修改"随之消失）。
  // 外部工具环境没提交成功时**不记**：让顶部继续显示"有未保存修改"，
  // 用户一眼就能看出"这次没全存上"（失败原因已由上面那条 EnvSaveFailed 提示）。
  if (envSaved) {
    markSynced();
  }
  // silent：`onEncodingChange` 的隐式保存（用户只改了个编码）不弹"保存成功"，
  // 避免与显式点击的提示混淆；失败仍然照报（静默失败是不能接受的）。
  if (!opts.silent) {
    Log(t('ScanSetting.Page.NodeConfigSaved'), '', 1);
  }
  return true;
}

// resetNodeConfig 已改为"撤销未保存修改"（见文件上方「未保存修改：判定 + 下发保护」一节）：
// 原实现只是弹了个"节点配置已重置"的提示、**没有真正改任何数据**（静默失效），已删除。

// 生命周期
let removeListener: (() => void) | null = null;

function nl2br(text: unknown): string {
  // 1. 处理 null, undefined, 或空字符串
  if (text === null || text === undefined || text === "") return "";

  // 2. 如果不是字符串类型（比如是数字或对象），先转成字符串
  let str: string;
  if (typeof text !== 'string') {
    try {
      // 如果是对象则转成 JSON 字符串，否则普通 toString
      str = typeof text === 'object' ? JSON.stringify(text) : String(text);
    } catch (e) {
      return "";
    }
  } else {
    str = text;
  }

  // 3. 现在可以安全地调用 replace 了
  return str
      .replace(/\\r\\n/g, "\n")
      .replace(/\\n/g, "\n")
      .replace(/\r\n/g, "\n");
}

onMounted(async () => {
  // 运行模式/控制器地址（2026-11-02 引入，2026-11-10 改为权威来源）：只读本端 config.yaml。
  // 控制器**不再下发**这两项，因此这里读到的值就是界面上长期显示的值，不会被下发冲掉。
  await refreshLocalRuntimeConfig();
  try {
    const res = await window.api?.getFonts();
    set.SystemFonts = [
      ...new Set(
          res.map((f: string) => f.replace(/"/g, ""))
      )
    ];//字体去重处理



    // 监听全局点击以关闭菜单
   window.addEventListener('click', closeContextMenu);
    // 从主进程获取 [{ group: 'Chinese', types: [...] }, ...]
    const groups = await getEncodingType(['Uint8Array']);
    if (groups) {
      set.EncodingGroups = groups;
    }
  } catch (e) {
    console.error("获取字体失败:", e);
  }
});

onBeforeUnmount(() => {
  window.removeEventListener('click', closeContextMenu);
});

// 订阅TCP连接状态改变
const unbind = tcpBus.onStatusChange((status: { connected?: boolean; reason?: string } | null) => {
  // 1. 检查 status 是否合法
  if (!status || typeof status !== 'object') {
    // console.warn("收到无效的 TCP 状态数据:", status);
    return;
  }

  // 2. 使用可选链(Optional Chaining) 或 默认值
  const isConnected = status.connected === true;
  tcpOnline.value = isConnected; // 保存配置时据此跳过"附属配置"提交（见 saveNodeConfig）

  if (isConnected) {
    console.log("[设置菜单] TCP 已连接");
    // 连上（含"注册到控制器之后的重连"）**必须补查一次开放注册窗口**（2026-11-10）：
    // 挂载时如果还没连上，那次查询会静默失败，开关就永远停在默认的"已关闭" ——
    // 用户在命令行 `enroll open --hours 2` 开了窗口、GUI 注册进来却显示关闭，就是这么来的。
    queryEnrollWindow();
  } else {
    // 明确判断为 false 时才清空，或者只要不是 true 就清空
    console.error("[设置菜单] TCP 已断开或连接失败，原因:", status.reason || '未知');
    set.GuiConfig.ScanNodeArr = []; // 清空扫描节点
  }
});

function setTcpOnReceiveGoData(): void {
  console.log('[设置菜单] 监听TCP任务数据初始化');

  unsubscribeTcp = tcpBus.on(
      'ScanSetting',
      (
          commStr1: string,
          commStr2: string,
          commStr3: string,
          commStr4: string,
          source: string,
          data: ArrayBuffer | number[]
      ) => {
        try {
          const uint8 = new Uint8Array(data as ArrayBuffer);
          const decoder = new TextDecoder('utf-8');
          const strData = decoder.decode(uint8);

          // 1. 安全解析
          const msg = safeParseMessage(strData) as TcpMessage | null;

          // 2. 先判断 msg 是否存在，再访问其属性
          if (!msg) {
            // console.warn("[设置菜单] 收到无效或无法解析的数据:", strData);
            return; // 直接跳出，避免后续报错
          }

          if (commStr2 === "sqlConn") {
            console.log("数据库连接是否成功", msg.CommandA);
            if (msg.CommandA === "sqlConnSuccess") { //数据库连接成功
              set.GuiConfig.DbConnectionResult = {
                Success: true,
                Message: msg.Data as string,
              };
            } else {
              set.GuiConfig.DbConnectionResult = {
                Success: false,
                Message: msg.Data as string,
              };
            }
          }

          // console.log("[设置菜单] vue收到有效数据, CommandA:", msg.CommandA);

          // 3. 根据命令类型分发逻辑
          if (msg.CommandA === "GetSetConfig") {
            // 确保传给更新函数的是对象
            if (msg.Data) TcpSetDataJson(msg.Data as Record<string, unknown>);
          } else if (msg.CommandA === "excCommand") {
            //othSet.FunctionResult ="收到数据指令回调XXXX";
           // othSet.FunctionResult ="收到数据指令回调完成";


            // 2026-09-06：设置组件接收指令详细日志（排查结果区不更新）
            console.log('[设置菜单][TCP回调] 进入 excCommand 分支 commStr1=' + commStr1 + ' commStr3=' + commStr3);
            // 收到结果：清除执行超时兜底定时器（2026-09-06）
            if (functionResultTimer) {
              clearInterval(functionResultTimer);
              functionResultTimer = null;
              console.log('[设置菜单][functionResultTimer] 设置 : functionResultTimer = null;');
            }
            // 4. 健壮性处理：确保 Data 是字符串后再传给 nl2br
            const resultData = typeof msg.Data === 'string' ? msg.Data : JSON.stringify(msg.Data);
            othSet.FunctionResult = nl2br(resultData);
            othSet.resultCollapsed = false; // 结果到达自动展开，防止折叠状态吞掉结果
            console.log('[设置菜单][TCP回调] FunctionResult 已设置（前100字）:', String(othSet.FunctionResult).slice(0, 100));
            // 2026-09-06：DOM 直写兜底（与全局事件通道一致）
            writeResultToDom(resultData);
           // othSet.FunctionResult ="收到数据指令回调完成";

          } else if (msg.CommandA === "GetEnrollWindowResult" || msg.CommandA === "SetEnrollWindowResult") {
            // 开放注册窗口状态（2026-09-19）：不弹窗，只更新开关/倒计时/口令
            const w = msg.Data?.window || msg.Data || {};
            enrollWindow.open = !!w.open;
            enrollWindow.expiresAt = w.expiresAt || '';
            enrollWindow.secret = w.secret || '';
            enrollWindow.nodeCount = Number(w.nodeCount) || 0;
            enrollWindow.v2Enabled = !!w.v2Enabled;
            // 免注册口令模式（2026-11-10）：决定第二个开关的勾选状态与状态胶囊文案
            enrollWindow.passwordless = !!w.passwordless;
            // 同身份冲突待确认（换机器时旧机器还在线）：由控制器随窗口状态一起下发
            enrollWindow.conflicts = Array.isArray(w.conflicts) ? w.conflicts : [];
            enrollWindow.mode = w.mode || null;
            refreshModeCountdown();
            if (msg.CommandA === "SetEnrollWindowResult") {
              if (!msg.Data?.success) {
                // 非关键错误 → 底部状态栏（用户不会去看控制台）
                tip(t('ScanSetting.Enroll.FailedTip') + (msg.Data?.message || ''));
              } else if (enrollAction === 'rotate') {
                // 重建窗口会作废旧口令，必须明确告知（否则运维手里那份口令静默失效）
                tip(t('ScanSetting.Enroll.RotateOkTip'));
              } else if (enrollAction === 'passwordless' && enrollWindow.open && enrollWindow.passwordless) {
                tip(t('ScanSetting.Enroll.PasswordlessOnTip'));
              }
              enrollAction = '';
            }
            startEnrollTimer();
            refreshEnrollCountdown();
          } else if (msg.CommandA === "RevokeNodeCertResult") {
            // 吊销结果：走底部状态栏（非关键信息不弹窗）
            if (msg.Data?.success) {
              tip(t('ScanSetting.Enroll.RevokeOkTip'));
            } else {
              tip(t('ScanSetting.Enroll.RevokeFailTip') + (msg.Data?.message || ''));
            }
          } else if (msg.CommandA === "ResolveIdentityConflictResult") {
            // 接管结果（2026-11-10）：成功时说明"旧连接已断开/新机器会自行连上"，
            // 失败给出原因；随后补查一次窗口状态，把 conflicts 列表刷新成最新。
            if (msg.Data?.success) {
              tip(msg.Data?.kicked ? t('ScanSetting.Enroll.ConflictKickedTip') : t('ScanSetting.Enroll.ConflictClearedTip'));
            } else {
              tip(t('ScanSetting.Enroll.ConflictFailedTip') + (msg.Data?.message || ''));
            }
            queryEnrollWindow();
          } else if (msg.CommandA === "ctrlPrepareV2Upgrade") {
            // 控制器广播"准备升级到 v2"：底部状态栏提示（不弹窗）。GUI 自身配置由用户重启生效；
            // 扫描节点/AiAgent 会自行写入配置并在重连时自动切换。
            tip(t('ScanSetting.Enroll.PrepareV2Tip', { time: msg.Data?.deadline ? new Date(msg.Data.deadline).toLocaleTimeString() : '' }));
          } else if (msg.CommandA === "ToolAuthRequest") {
            // 扫描节点请求授权外部工具：弹窗让当前 GUI 用户确认/拒绝
            toolAuthBatch.value = msg.Data || null;
            if (toolAuthBatch.value) showToolAuthModal.value = true;
          }
        } catch (err) {
          // 打印完整的错误堆栈，方便定位
          console.error('❌ [设置菜单] handleReceivedData 运行时崩溃:', err);
        }
      }
  );
}

onMounted(() => {
  window.addEventListener('keydown', handleEscKey);
  // 2026-09-06：双通道兜底——接收 App.vue 全局入口转发的 excCommand 结果
  window.addEventListener('exc-command-result', onGlobalExcResult as EventListener);

  // 订阅 Electron 数据
  setTcpOnReceiveGoData();
  // 接入后主动查询各扫描节点待授权工具（防启动消息过期）
  queryToolAuth();
  // 查询开放注册窗口状态（2026-09-19）：让设置页一打开就显示真实开关与倒计时
  queryEnrollWindow();

  // 主动拉取一次设置配置（含 ScanNodeArr/AiAgentArr 节点数组）：
  // 控制器只在 GUI 注册握手时推一次 GetSetConfig，若该次推送丢失（如解密失败/旧连接竞态），
  // 本组件此前没有任何拉取兜底，引擎节点管理两个列表就会一直是空的。挂载时拉一次可自愈。
  const guiConfReq = { CommandA: 'GetGuiConfig', Data: {} };
  window.api?.TcpSend('MainGui', guiConfReq.CommandA, '', '', JSON.stringify(guiConfReq));

  /*if (window.api?.onReceiveGoData) {
    window.api?.onReceiveGoData(( commStr1,commStr2,commStr3,commStr4,source,data) => {
      try {
        const uint8 = new Uint8Array(data);
        const decoder = new TextDecoder('utf-8');
        const strData = decoder.decode(uint8);
        const msg = safeParseMessage(strData);
        console.log("[设置菜单] vue收到 tcp数据 ========:",commStr3);
        if (msg) {
          if (msg.CommandA ==="GetSetConfig"){
            TcpSetDataJson(msg.Data);//收到默认配置设置json数据,解析并更新菜单
          }else if(msg.CommandA ==="excCommand"){
            othSet.FunctionResult = nl2br(msg.Data);
          }

        } else {
          console.log("[设置菜单]无效输入，跳过处理:", strData);
        }

        serverResponseTcp.value = strData;
      } catch (err) {
        console.error('[设置菜单]❌ handleReceivedData 异常:', err.stack); // 堆栈完整
      }
    });
  }*/
});

onUnmounted(() => {
  stopEnrollTimer(); // 清掉开放注册倒计时定时器
  window.removeEventListener('keydown', handleEscKey);
  // 2026-09-06：双通道兜底——移除全局 excCommand 结果监听
  window.removeEventListener('exc-command-result', onGlobalExcResult as EventListener);
  if (removeListener) {
    removeListener();
    removeListener = null;
  }

  unbind(); // 必须TCP连接状态取消订阅，防止内存泄漏

  if (unsubscribeTcp) {
    unsubscribeTcp();
    unsubscribeTcp = null;
  }
});
</script>
