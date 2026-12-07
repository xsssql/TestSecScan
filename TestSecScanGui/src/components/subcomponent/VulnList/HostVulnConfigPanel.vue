<!-- HostVulnConfigPanel.vue - 主机漏洞模板配置面板（2026-10-24）
     位于「漏洞配置」与「Go模板配置」之间（VulnList activeMainTab='hostconfig'）。
     三个子页签：基本信息（复用 VulnBasicInfo）/ 协议解析（多轮发包步骤链 + 实测按钮）/
     CVE 规则（区间规则表格 + CSV 批量导入/导出）。
     保存/新增/清空复用 VulnList 的同款事件链（save-vuln 等），零后端新增。 -->
<template>
  <section class="hvc-panel glass2">
    <!-- 顶部操作（与漏洞配置同款事件，由父组件 VulnList 处理） -->
    <div class="hvc-actions">
      <button @click="$emit('add-vuln')" class="hvc-btn hvc-btn-primary">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
        {{ $t('common.add') }}
      </button>
      <button @click="$emit('clear-config')" class="hvc-btn hvc-btn-warning">{{ $t('VulnCfg.Action.ClearConfig') }}</button>
      <button @click="$emit('edit-vuln')" :disabled="!hasSelected" class="hvc-btn hvc-btn-secondary">{{ $t('VulnCfg.Action.UpdateVuln') }}</button>
      <button @click="$emit('save-vuln')" class="hvc-btn hvc-btn-success">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="20 6 9 17 4 12"/></svg>
        {{ $t('VulnWasm.Action.AddSaveVuln') }}
      </button>
    </div>

    <!-- 子页签 -->
    <nav class="hvc-subtabs">
      <button class="hvc-subtab" :class="{ active: activeTab === 'basic' }" @click="activeTab = 'basic'">{{ $t('VulnCfg.Section.BasicInfo') }}</button>
      <button class="hvc-subtab" :class="{ active: activeTab === 'probe' }" @click="activeTab = 'probe'">{{ $t('HostVuln.Tab.Probe') }}</button>
      <button class="hvc-subtab" :class="{ active: activeTab === 'rules' }" @click="activeTab = 'rules'">
        {{ $t('HostVuln.Tab.Rules') }}
        <span v-if="rules.length" class="hvc-chip">{{ rules.length }}</span>
      </button>
    </nav>

    <div class="hvc-body">
      <!-- 基本信息复用 -->
      <VulnBasicInfo v-show="activeTab === 'basic'" :VulnConf="props.VulnConf" :expanded-field="''" :poc-languages="props.pocLanguages" />

      <!-- 协议解析 -->
      <div v-show="activeTab === 'probe'" class="hvc-tab-body">
        <div class="hvc-card glass2">
          <div class="hvc-card-head">{{ $t('HostVuln.Probe.BasicTitle') }}</div>
          <div class="hvc-grid">
            <div class="hvc-field">
              <label>{{ $t('HostVuln.Probe.ServiceName') }}</label>
              <input v-model="probe.ServiceName" class="hvc-input" placeholder="redis / mysql / pgsql ...">
            </div>
            <div class="hvc-field">
              <label>{{ $t('HostVuln.Probe.Network') }}</label>
              <select v-model="probe.Network" class="hvc-input">
                <option value="tcp">TCP</option>
                <option value="udp">UDP</option>
              </select>
            </div>
            <div class="hvc-field">
              <label>{{ $t('HostVuln.Probe.TLSMode') }}<TipDot :tip="$t('HostVuln.Probe.TLSModeHint')"/></label>
              <select v-model="probe.TLSMode" class="hvc-input">
                <option value="auto">auto</option>
                <option value="tls">tls</option>
                <option value="plain">plain</option>
              </select>
            </div>
            <div class="hvc-field">
              <label>{{ $t('HostVuln.Probe.Ports') }}<TipDot :tip="$t('HostVuln.Probe.PortsHint')"/></label>
              <input v-model="probe.Ports" class="hvc-input" placeholder="6379 / 53,161">
            </div>
            <div class="hvc-field hvc-field-wide">
              <label>{{ $t('HostVuln.Probe.Identify') }}（RE2）</label>
              <div class="hvc-regex-row">
                <input v-model="probe.Identify" class="hvc-input hvc-mono" placeholder="redis_version">
                <select v-model.number="probe.IdentifyStep" class="hvc-input hvc-scope-sel" :title="$t('HostVuln.Probe.MatchScopeHint')">
                  <option :value="0">{{ $t('HostVuln.Probe.MatchAll') }}</option>
                  <option v-for="n in stepCount" :key="n" :value="n">{{ $t('HostVuln.Probe.MatchStepN', { n }) }}</option>
                </select>
              </div>
            </div>
            <div class="hvc-field hvc-field-wide">
              <label>{{ $t('HostVuln.Probe.VersionExtract') }}（RE2，第1捕获组）<TipDot :tip="$t('HostVuln.Probe.VersionExtractHint')"/></label>
              <div class="hvc-regex-row">
                <input v-model="probe.VersionExtract" class="hvc-input hvc-mono" placeholder="redis_version:([0-9.]+)">
                <select v-model.number="probe.VersionStep" class="hvc-input hvc-scope-sel" :title="$t('HostVuln.Probe.MatchScopeHint')">
                  <option :value="0">{{ $t('HostVuln.Probe.MatchAll') }}</option>
                  <option v-for="n in stepCount" :key="n" :value="n">{{ $t('HostVuln.Probe.MatchStepN', { n }) }}</option>
                </select>
              </div>
            </div>
          </div>
        </div>

        <!-- 步骤链 -->
        <div class="hvc-card glass2">
          <div class="hvc-card-head">
            {{ $t('HostVuln.Probe.StepsTitle') }}
            <TipDot :tip="$t('HostVuln.Probe.StepsHint')"/>
            <button class="hvc-btn hvc-btn-mini" @click="addStep">+ {{ $t('common.add') }}</button>
          </div>
          <div v-if="!probe.Steps || !probe.Steps.length" class="hvc-empty">{{ $t('HostVuln.Probe.NoSteps') }}</div>
          <div v-for="(st, i) in probe.Steps" :key="i" class="hvc-step glass2">
            <div class="hvc-step-head">
              <span class="hvc-chip">{{ $t('HostVuln.Probe.StepN', { n: i + 1 }) }}</span>
              <!-- 2026-11-07 SSH 方言：步骤类型（判定是派生的，与节点 sshStepKind 同口径）；
                   切换时按目标类型写规范字段集（见 utils/hostProbeStepKind.ts，SSH 链禁止 SendHex） -->
              <select class="hvc-input hvc-sm hvc-step-kind"
                      :value="stepKindOf(st)"
                      :title="$t('HostVuln.Probe.StepKindHint')"
                      @change="onStepKindChange(st, ($event.target as HTMLSelectElement).value as any)">
                <option value="raw">{{ $t('HostVuln.Probe.KindRaw') }}</option>
                <option value="sshauth">{{ $t('HostVuln.Probe.KindSshAuth') }}</option>
                <option value="sshexec">{{ $t('HostVuln.Probe.KindSshExec') }}</option>
              </select>
              <span class="hvc-step-tools">
                <button v-if="stepKindOf(st) === 'raw'" class="hvc-btn hvc-btn-mini" :class="{ 'is-on': stepView(i) === 'hex' }"
                        :title="$t('common.toggleHex')" @click="toggleStepView(i)">
                  <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="18" height="18" rx="2"/><path d="M8 8h.01M12 8h.01M16 8h.01M8 12h.01M12 12h.01M16 12h.01M8 16h.01M12 16h.01M16 16h.01"/></svg>
                  {{ stepView(i) === 'hex' ? $t('HostVuln.Probe.ViewText') : $t('HostVuln.Probe.ViewHex') }}
                </button>
                <button class="hvc-x" @click="probe.Steps!.splice(i, 1)">×</button>
              </span>
            </div>
            <div class="hvc-grid">
              <div class="hvc-field">
                <label>{{ $t('HostVuln.Probe.Wait') }}<TipDot :tip="$t('HostVuln.Probe.WaitHint')"/></label>
                <input v-model="st.Wait" class="hvc-input hvc-mono" placeholder="N / FATAL / ^SSH-">
              </div>
              <!-- ReadTimeout/DelayMs 仅原始字节步有意义（SSH 步由引擎固定时序驱动） -->
              <div v-if="stepKindOf(st) === 'raw'" class="hvc-field">
                <label>{{ $t('HostVuln.Probe.ReadTimeout') }}</label>
                <input v-model.number="st.ReadTimeout" type="number" min="1" max="30" class="hvc-input">
              </div>
              <!-- 2026-10-26 多步引擎重设计：步前延迟（适配服务器处理节奏，如 SMTP 分步/认证挑战） -->
              <div v-if="stepKindOf(st) === 'raw'" class="hvc-field">
                <label>{{ $t('HostVuln.Probe.StepDelay') }}<TipDot :tip="$t('HostVuln.Probe.StepDelayHint')"/></label>
                <input v-model.number="st.DelayMs" type="number" min="0" max="5000" step="50" class="hvc-input">
              </div>
              <!-- 2026-10-25 SendHex 铺满整行（跨全部网格列）：文本/Hex 双视图同宽——
                   压在半宽网格列里 Hex 编辑区没有施展空间（用户需求：Hex 窗口铺满屏幕宽度） -->
              <div v-if="stepKindOf(st) === 'raw'" class="hvc-field hvc-field-full">
                <label>{{ $t('HostVuln.Probe.SendHex') }}<TipDot :tip="$t('HostVuln.Probe.SendHexHint')"/></label>
                <textarea v-if="stepView(i) === 'text'" v-model="st.SendHex" class="hvc-input hvc-mono hvc-hexarea"
                          :placeholder="$t('HostVuln.Probe.SendHexPh')"></textarea>
                <div v-else class="hvc-hexeditor-box">
                  <!-- format="hex"：SendHex 是 hex 串，auto 嗅探会把纯 hex 串误判成 base64（2026-10-31） -->
                  <HexEditor :rawText="st.SendHex" format="hex" style="height:100%" @bytes-change="(b: any) => onStepBytes(i, b)" />
                </div>
              </div>
              <!-- 2026-11-07 SSH 认证步编辑组（引擎在同一连接的加密通道内按步骤顺序逐次认证） -->
              <template v-if="stepKindOf(st) === 'sshauth'">
                <div class="hvc-field">
                  <label>{{ $t('HostVuln.Probe.SSHUser') }}<TipDot :tip="$t('HostVuln.Probe.StepKindHint')"/></label>
                  <input v-model="st.SSHUser" class="hvc-input hvc-mono" :placeholder="$t('HostVuln.Probe.SSHUserPh')">
                </div>
                <div class="hvc-field">
                  <label>{{ $t('HostVuln.Probe.SSHPassword') }}</label>
                  <input v-model="st.SSHPassword" class="hvc-input hvc-mono" :placeholder="$t('HostVuln.Probe.SSHPasswordPh')">
                </div>
                <div class="hvc-field">
                  <label>{{ $t('HostVuln.Probe.SSHRepeat') }}<TipDot :tip="$t('HostVuln.Probe.SSHRepeatHint')"/></label>
                  <input v-model.number="st.SSHRepeat" type="number" min="0" max="1024" class="hvc-input">
                </div>
                <div class="hvc-field">
                  <label>{{ $t('HostVuln.Probe.SSHExpect') }}<TipDot :tip="$t('HostVuln.Probe.SSHExpectHint')"/></label>
                  <select v-model="st.SSHExpect" class="hvc-input">
                    <option value="">{{ $t('HostVuln.Probe.SSHExpectNone') }}</option>
                    <option value="deny">{{ $t('HostVuln.Probe.SSHExpectDeny') }}</option>
                    <option value="accept">{{ $t('HostVuln.Probe.SSHExpectAccept') }}</option>
                  </select>
                </div>
              </template>
              <!-- 2026-11-07 SSH exec 步编辑组（认证成功后执行旁证命令，输出参与正则匹配） -->
              <div v-if="stepKindOf(st) === 'sshexec'" class="hvc-field hvc-field-wide">
                <label>{{ $t('HostVuln.Probe.SSHExec') }}<TipDot :tip="$t('HostVuln.Probe.SSHExecHint')"/></label>
                <input v-model="st.SSHExec" class="hvc-input hvc-mono" :placeholder="$t('HostVuln.Probe.SSHExecPh')">
              </div>
            </div>
          </div>
        </div>

        <!-- 测试 -->
        <div class="hvc-card glass2">
          <div class="hvc-card-head">{{ $t('HostVuln.Test.Title') }}<TipDot :tip="$t('HostVuln.Test.Hint')"/></div>
          <div class="hvc-test-row">
            <input v-model="testHost" class="hvc-input hvc-mono" :placeholder="$t('HostVuln.Test.HostPh')">
            <input v-model.number="testPort" type="number" min="1" max="65535" class="hvc-input hvc-mono" :placeholder="$t('HostVuln.Test.PortPh')">
            <select v-model="testNetwork" class="hvc-input" :title="$t('HostVuln.Test.NetworkHint')">
              <option value="tcp">TCP</option>
              <option value="udp">UDP</option>
            </select>
            <button class="hvc-btn hvc-btn-primary" :disabled="testBusy || !testHost || !testPort" @click="runTest">{{ $t('HostVuln.Test.Run') }}</button>
          </div>
          <div v-if="testResult" class="hvc-test-result glass2">
            <div class="hvc-tr-line">
              <span class="hvc-chip" :class="testResult.OK ? 'ok' : 'bad'">{{ testResult.OK ? 'OK' : 'FAIL' }}</span>
              <span v-if="testResult.Network" class="hvc-chip">{{ testResult.Network.toUpperCase() }}</span>
              <span v-if="testResult.TLSUsed" class="hvc-chip">TLS</span>
              <span class="hvc-chip" :class="testResult.Identified ? 'ok' : 'bad'">{{ testResult.Identified ? $t('HostVuln.Test.Identified') : $t('HostVuln.Test.NotIdentified') }}</span>
              <span v-if="testResult.Component" class="hvc-chip">{{ testResult.Component }}</span>
              <span v-if="testResult.Version" class="hvc-chip ver">v{{ testResult.Version }}</span>
            </div>
            <div v-if="testResult.Err" class="hvc-tr-err">{{ testResult.Err }}</div>

            <!-- 分步响应：逐步 Hex 高亮（可在 Hex 里选中一段 → 生成确认/版本正则）
                 2026-10-31：HexEditor 一律传 format="hex"——节点回传的 rsp.Hex 是 hex 串，
                 auto 嗅探会把纯 hex 串误判成 base64 并 atob 成乱码（78 字节 MySQL 握手包实锤），
                 Decoded text 里看不到 mysql/版本就是这个原因。护栏：tests/hexEditorHexFormat.test.ts -->
            <div v-if="stepResps.length" class="hvc-stepresps">
              <div class="hvc-stepresp-head">{{ $t('HostVuln.Test.StepRespsTitle') }}<TipDot :tip="$t('HostVuln.Test.GenRegexHint')"/></div>
              <div v-for="rsp in stepResps" :key="rsp.Index" class="hvc-stepresp glass2">
                <div class="hvc-stepresp-bar">
                  <span class="hvc-chip">{{ $t('HostVuln.Probe.StepN', { n: rsp.Index }) }}</span>
                  <span class="hvc-stepresp-len">{{ $t('HostVuln.Test.RespLen', { n: rsp.Hex ? rsp.Hex.length / 2 : 0 }) }}</span>
                  <!-- 2026-10-26 多步引擎重设计：每步耗时（延迟+发送+读到静默），调多步时序用 -->
                  <span v-if="rsp.ElapsedMs > 0" class="hvc-stepresp-len">{{ $t('HostVuln.Test.RespElapsed', { n: rsp.ElapsedMs }) }}</span>
                  <span class="hvc-stepresp-sel" v-if="stepSel[rsp.Index] && stepSel[rsp.Index].s >= 0">
                    {{ $t('HostVuln.Test.SelRange', { s: stepSel[rsp.Index].s, e: stepSel[rsp.Index].e }) }}
                  </span>
                  <span class="hvc-stepresp-actions">
                    <!-- 生成模式（2026-10-31）：字符查找=选区原样字面化；正则提取=前后可打印
                         内容作锚、选中部分泛化并捕获（提取版本号等动态内容，避免每个版本一条规则） -->
                    <select v-model="genMode" class="hvc-input hvc-sm hvc-genmode" :title="$t('HostVuln.Test.GenModeHint')">
                      <option value="literal">{{ $t('HostVuln.Test.GenModeLiteral') }}</option>
                      <option value="anchor">{{ $t('HostVuln.Test.GenModeAnchor') }}</option>
                    </select>
                    <button class="hvc-btn hvc-btn-mini" @click="applySelRegex(rsp.Index, 'identify')">{{ $t('HostVuln.Test.GenIdentify') }}</button>
                    <button class="hvc-btn hvc-btn-mini" @click="applySelRegex(rsp.Index, 'version')">{{ $t('HostVuln.Test.GenVersion') }}</button>
                    <button class="hvc-btn hvc-btn-mini" @click="applySelRegex(rsp.Index, 'identify', true)">{{ $t('HostVuln.Test.GenIdentifyStep') }}</button>
                    <button class="hvc-btn hvc-btn-mini" @click="applySelRegex(rsp.Index, 'version', true)">{{ $t('HostVuln.Test.GenVersionStep') }}</button>
                  </span>
                </div>
                <div class="hvc-stepresp-text hvc-mono" v-if="rsp.Text">{{ rsp.Text }}</div>
                <div v-if="rsp.Hex" class="hvc-stepresp-hex">
                  <HexEditor :rawText="rsp.Hex" format="hex" readonly style="height:100%"
                             @selection="(s: number, e: number) => onStepSel(rsp.Index, s, e)" />
                </div>
                <!-- 2026-10-25 该步无响应空态：读超时内没收到数据时明确提示，
                     避免空 Hex 框被误认为实测功能没生效 -->
                <div v-else class="hvc-stepresp-noresp">{{ $t('HostVuln.Test.NoResp') }}</div>
              </div>
            </div>
            <div v-else-if="testResult.RawText" class="hvc-tr-raw hvc-mono">{{ testResult.RawText }}</div>

            <div v-if="testResult.RuleHits && testResult.RuleHits.length" class="hvc-tr-rules">
              <span v-for="h in testResult.RuleHits" :key="h.CVEId" class="hvc-chip" :class="h.Hit ? 'ok' : ''">
                {{ h.CVEId }}{{ h.Hit ? ' ✓' : '' }}
              </span>
            </div>
          </div>
        </div>

        <!-- HEX 报文面板（2026-10-31）：仿数据包重放的 Hex 视图。范围选全部（各步响应拼接）或单步
             （发送=该步 SendHex / 接收=节点回执 Hex 对照）；单步接收区选中字节可继续用上方
             「生成确认/版本正则」按钮（选区写回同一步的 stepSel）。
             HexEditor 一律传 format="hex"（auto 嗅探把纯 hex 串误判成 base64，2026-10-31 修复）。 -->
        <div v-if="testResult" class="hvc-card glass2">
          <div class="hvc-card-head">
            {{ $t('HostVuln.Test.HexTitle') }}<TipDot :tip="$t('HostVuln.Test.HexHint')"/>
            <select v-model="hexScopeSel" class="hvc-input hvc-hex-scope">
              <option value="all">{{ $t('HostVuln.Test.HexScopeAll') }}</option>
              <option v-for="rsp in stepResps" :key="rsp.Index" :value="String(rsp.Index)">
                {{ $t('HostVuln.Probe.StepN', { n: rsp.Index }) }}
              </option>
            </select>
          </div>
          <template v-if="hexScopeNum > 0">
            <div class="hvc-hex-sec">
              <div class="hvc-hex-sec-label">
                {{ $t('HostVuln.Test.HexSent') }}
                <span v-if="hexPanel.sent" class="hvc-hex-len">{{ $t('HostVuln.Test.RespLen', { n: hexPanel.sentLen }) }}</span>
              </div>
              <HexEditor v-if="hexPanel.sent" :rawText="hexPanel.sent" format="hex" readonly class="hvc-hex-box"/>
              <!-- 2026-11-07 SSH 步：引擎脚本执行（握手/认证/exec 由协议栈驱动），无原始发送报文 -->
              <div v-else-if="hexPanel.sshStep" class="hvc-hex-nosent">{{ $t('HostVuln.Test.HexSshSent') }}</div>
              <div v-else class="hvc-hex-nosent">{{ $t('HostVuln.Test.HexNoSent') }}</div>
            </div>
            <div class="hvc-hex-sec">
              <div class="hvc-hex-sec-label">
                {{ $t('HostVuln.Test.HexRecv') }}
                <span v-if="hexPanel.recv" class="hvc-hex-len">{{ $t('HostVuln.Test.RespLen', { n: hexPanel.recvLen }) }}</span>
              </div>
              <HexEditor v-if="hexPanel.recv" :rawText="hexPanel.recv" format="hex" readonly class="hvc-hex-box"
                         @selection="(s: number, e: number) => onStepSel(hexScopeNum, s, e)"/>
              <div v-else class="hvc-hex-nosent">{{ $t('HostVuln.Test.NoResp') }}</div>
            </div>
          </template>
          <div v-else class="hvc-hex-sec">
            <div class="hvc-hex-sec-label">
              {{ $t('HostVuln.Test.HexRecv') }}
              <span v-if="hexPanel.recv" class="hvc-hex-len">{{ $t('HostVuln.Test.RespLen', { n: hexPanel.recvLen }) }}</span>
            </div>
            <HexEditor v-if="hexPanel.recv" :rawText="hexPanel.recv" format="hex" readonly class="hvc-hex-box hvc-hex-box-tall"/>
            <div v-else class="hvc-hex-nosent">{{ $t('HostVuln.Test.NoResp') }}</div>
          </div>
        </div>
      </div>

      <!-- CVE 规则 -->
      <div v-show="activeTab === 'rules'" class="hvc-tab-body">
        <div class="hvc-card glass2">
          <div class="hvc-card-head">
            {{ $t('HostVuln.Rules.Title') }}<TipDot :tip="$t('HostVuln.Rules.Hint')"/>
            <button class="hvc-btn hvc-btn-mini" @click="addRule">+ {{ $t('common.add') }}</button>
            <button class="hvc-btn hvc-btn-mini" @click="importCsv">{{ $t('HostVuln.Rules.ImportCsv') }}</button>
            <button class="hvc-btn hvc-btn-mini" :disabled="!rules.length" @click="exportCsv">{{ $t('HostVuln.Rules.ExportCsv') }}</button>
            <input ref="csvFile" type="file" accept=".csv,.json" style="display:none" @change="onCsvFile">
          </div>
          <div v-if="!rules.length" class="hvc-empty">{{ $t('HostVuln.Rules.Empty') }}</div>
          <table v-else class="hvc-table">
            <thead>
            <tr>
              <th style="width:150px">CVE</th>
              <th style="width:110px">{{ $t('HostVuln.Rules.MinVer') }}</th>
              <th style="width:110px">{{ $t('HostVuln.Rules.MaxVer') }}</th>
              <th style="width:90px">{{ $t('HostVuln.Rules.Level') }}</th>
              <th>{{ $t('HostVuln.Rules.Title') }}</th>
              <th style="width:200px">{{ $t('HostVuln.Rules.FixedHint') }}</th>
              <th style="width:140px">{{ $t('HostVuln.Rules.Match') }}</th>
              <th style="width:30px"></th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="(r, i) in rules" :key="i">
              <td><input v-model="r.CVEId" class="hvc-input hvc-mono hvc-sm"></td>
              <td><input v-model="r.MinVer" class="hvc-input hvc-mono hvc-sm" placeholder="8.5.0"></td>
              <td><input v-model="r.MaxVer" class="hvc-input hvc-mono hvc-sm" placeholder="9.8.0"></td>
              <td>
                <select v-model="r.Level" class="hvc-input hvc-sm">
                  <option value="critical">critical</option>
                  <option value="high">high</option>
                  <option value="medium">medium</option>
                  <option value="low">low</option>
                </select>
              </td>
              <td><input v-model="r.Title" class="hvc-input hvc-sm"></td>
              <td><input v-model="r.FixedHint" class="hvc-input hvc-sm"></td>
              <td><input v-model="r.Match" class="hvc-input hvc-mono hvc-sm" :placeholder="$t('HostVuln.Rules.MatchPh')" :title="$t('HostVuln.Rules.MatchTip')"></td>
              <td><button class="hvc-x" @click="rules.splice(i, 1)">×</button></td>
            </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { ref, computed, reactive, watch, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
import TipDot from '@/components/common/TipDot.vue'
import VulnBasicInfo from '@/components/subcomponent/VulnList/VulnBasicInfo.vue'
import HexEditor from '@/components/js/HexEditor.vue'
import { buildAnchorRegex, literalizeHexSeg } from '@/components/js/utils/hostProbeGenRegex.ts'
import { stepKindOf, setStepKind, normalizeStepSshFields, SSH_STEP_DEFAULTS } from '@/components/js/utils/hostProbeStepKind.ts'

const { t } = useI18n()

const props = defineProps({
  hasSelected: { type: Boolean, default: false },
  VulnConf: { type: Object, default: () => ({}) },
  pocLanguages: { type: Array, default: () => ['cn', 'en'] },
})

defineEmits(['add-vuln', 'edit-vuln', 'clear-config', 'save-vuln'])

const activeTab = ref<string>('basic')

// 当前编辑的是否为主机漏洞模板（ScanCategory 由入口页面决定，见 VulnList.addVuln/editVulnInline）
const isHostTpl = computed<boolean>(() => (props.VulnConf?.ScanCategory || 'web') === 'host')

// 非主机模板时返回的只读空探针/规则：**绝不写回 VulnConf**。
// 本组件在 VulnList 中以 v-show 常驻渲染，编辑 Web 模板时模板里的 probe/rules 同样会被求值——
// 旧实现在这里无条件初始化 HostProbe 并把 ScanCategory 改成 'host'，污染了共享的 VulnConf：
// Web 编辑页的 VulnBasicInfo 随即被判定为主机模板（测试深度/特权漏洞/置信度/语言/指纹全部隐藏），
// 保存时还会给 Web POC 带上一个空 HostProbe。2026-10-29 用户报障根因，勿再写回。
const EMPTY_PROBE: any = {
  ServiceName: '', Network: 'tcp', TLSMode: 'auto', Ports: '',
  Steps: [], Identify: '', IdentifyStep: 0, VersionExtract: '', VersionStep: 0,
}
const EMPTY_RULES: any[] = []

// 探针与规则直接挂在 VulnConf 上（保存整体透传；只在 host 模板下初始化）
const probe = computed<any>(() => {
  if (!isHostTpl.value) return EMPTY_PROBE
  if (!props.VulnConf.HostProbe) {
    props.VulnConf.HostProbe = {
      ServiceName: '', Network: 'tcp', TLSMode: 'auto', Ports: '',
      Steps: [], Identify: '', IdentifyStep: 0, VersionExtract: '', VersionStep: 0,
    }
  }
  const p = props.VulnConf.HostProbe
  // 旧模板补默认（2026-10-25 新字段：0=全部拼接匹配，原行为）
  if (typeof p.IdentifyStep !== 'number') p.IdentifyStep = 0
  if (typeof p.VersionStep !== 'number') p.VersionStep = 0
  // 2026-11-07 SSH 方言：旧模板步骤补 SSH 字段默认值（不覆盖已有值；编辑保存后字段形状统一）
  for (const st of (Array.isArray(p.Steps) ? p.Steps : [])) normalizeStepSshFields(st)
  return p
})
const rules = computed<any[]>(() => {
  if (!isHostTpl.value) return EMPTY_RULES
  if (!Array.isArray(props.VulnConf.HostRules)) props.VulnConf.HostRules = []
  return props.VulnConf.HostRules
})

function addStep(): void {
  probe.value.Steps = probe.value.Steps || []
  // 2026-11-07 SSH 方言：新步骤带全字段默认值（全空 = 原始字节步；模板 JSON 字段形状统一）
  probe.value.Steps.push({ SendHex: '', Wait: '', ReadTimeout: 2, DelayMs: 0, ...SSH_STEP_DEFAULTS })
}

// onStepKindChange 步骤类型下拉切换：按目标类型写入规范字段集（utils/hostProbeStepKind.ts，
// 与节点 sshStepKind 同口径——SSH 链清 SendHex、raw 清 SSH 字段、认证步补默认用户）
function onStepKindChange(st: any, kind: 'raw' | 'sshauth' | 'sshexec'): void {
  setStepKind(st, kind)
}
function addRule(): void {
  rules.value.push({ CVEId: '', MinVer: '', MaxVer: '', Level: 'high', Title: '', FixedHint: '', Match: '' })
}

// ── 步骤数（匹配范围下拉 options）与 SendHex 双视图（2026-10-25）──
const stepCount = computed<number>(() => (probe.value.Steps?.length ?? 0))

// 每步的编辑视图：text=多行 hex 文本 / hex=HexEditor 高亮编辑（组件内状态，不随模板序列化）
const stepViewModes = reactive<Record<number, 'text' | 'hex'>>({})
function stepView(i: number): 'text' | 'hex' { return stepViewModes[i] === 'hex' ? 'hex' : 'text' }
function toggleStepView(i: number): void { stepViewModes[i] = stepView(i) === 'hex' ? 'text' : 'hex' }

// bytesToHex 字节数组 → 连续小写 hex 串（SendHex 存储格式）
function bytesToHex(b: Uint8Array): string {
  let out = ''
  for (let i = 0; i < b.length; i++) out += b[i].toString(16).padStart(2, '0')
  return out
}

// HexEditor 编辑回写：字节 → hex 串存回步骤（hex 允许换行/空格，节点侧解码时去全部空白）
function onStepBytes(i: number, bytes: Uint8Array): void {
  const st = probe.value.Steps?.[i]
  if (!st) return
  st.SendHex = bytesToHex(bytes)
}

// ── 测试（MainGui/TestHostProbe → 控制器中转节点实测 → HostProbeTestResult）──
const testHost = ref<string>('')
const testPort = ref<number>(0)
// 测试网络层（2026-10-25）：默认跟随探针配置，可在测试时临时覆盖（不必改探针本身）
const testNetwork = ref<string>('tcp')
const testBusy = ref<boolean>(false)
const testResult = ref<any>(null)
let unsubTcp: (() => void) | null = null

// 探针网络层变化时同步测试下拉默认值（用户仍可临时改）
watch(() => probe.value.Network, (v: string) => { testNetwork.value = v === 'udp' ? 'udp' : 'tcp' }, { immediate: true })

// 分步响应（节点回执 StepResps；旧节点不回时为空数组，退化为 RawText 总览）
const stepResps = computed<any[]>(() => (Array.isArray(testResult.value?.StepResps) ? testResult.value.StepResps : []))

// 每步 Hex 视图的选区（字节偏移 [s, e] 闭区间；-1=无选区）
const stepSel = reactive<Record<number, { s: number; e: number }>>({})
function onStepSel(stepIdx: number, s: number, e: number): void {
  stepSel[stepIdx] = { s, e }
}
function resetStepSel(): void {
  for (const k of Object.keys(stepSel)) delete stepSel[Number(k)]
}

function runTest(): void {
  if (testBusy.value) return
  testBusy.value = true
  testResult.value = null
  hexScopeSel.value = 'all'
  resetStepSel()
  setTimeout(() => { testBusy.value = false }, 15000) // 回执兜底
  window.api?.TcpSend('MainGui', 'TestHostProbe', '', '', JSON.stringify({
    CommandA: 'TestHostProbe',
    Data: {
      Probe: { ...probe.value, Network: testNetwork.value }, // 测试时以测试区下拉为准
      Rules: rules.value.map((r: any) => ({ ...r })),
      Host: testHost.value, Port: testPort.value,
    },
  }))
}

// ── HEX 报文面板（2026-10-31）：仿数据包重放的 Hex 视图 ──
// 范围：all=各步响应拼接（RawHex，节点截断 2KB）；N=第 N 步的 发送(SendHex)/接收(StepResp.Hex) 对照。
// 单步接收区的选区写回同一步的 stepSel，复用上方「生成确认/版本正则」按钮。
const hexScopeSel = ref<string>('all')
const hexScopeNum = computed<number>(() => {
  const n = Number(hexScopeSel.value)
  return Number.isFinite(n) && n > 0 ? n : 0
})
const hexPanel = computed<{ sent: string | null; sentLen: number; recv: string; recvLen: number; sshStep: boolean }>(() => {
  if (!testResult.value) return { sent: null, sentLen: 0, recv: '', recvLen: 0, sshStep: false }
  if (hexScopeNum.value > 0) {
    const st = probe.value.Steps?.[hexScopeNum.value - 1]
    const rsp = stepResps.value.find((r: any) => r.Index === hexScopeNum.value)
    // 2026-11-07 SSH 方言：SSH 步由引擎脚本执行（无原始发送报文），发送区显示说明文案
    const sshStep = stepKindOf(st) !== 'raw'
    const sent = String(st?.SendHex || '')
    const recv = String(rsp?.Hex || '')
    return { sent, sentLen: sent.length / 2, recv, recvLen: recv.length / 2, sshStep }
  }
  const recv = String(testResult.value.RawHex || stepResps.value.map((r: any) => r.Hex || '').join(''))
  return { sent: null, sentLen: 0, recv, recvLen: recv.length / 2, sshStep: false }
})

// ── 选中生成正则（2026-10-25；2026-10-31 起双模式）──
// literal（字符查找）：选区字面化为 RE2 pattern（可打印 ASCII 元字符转义，其余 \xHH），
//   与节点侧 compileProbeRegex 的 Latin-1 字节匹配语义配套；kind=version 外包捕获组。
// anchor（正则提取）：以选区前后紧邻的可打印内容为锚（各 ≤16 字节），选中部分按字符
//   构成泛化为字符类——解决"选中 5.7.26 生成 (5\.7\.26) 换个版本就失效"：版本正则的
//   捕获组只包泛化段（提取"中间的版本号"），确认正则表达"这个位置存放组件名"。
//   纯函数在 utils/hostProbeGenRegex.ts（含单测）。setStep=true 同时把匹配范围设为该步。
const genMode = ref<'literal' | 'anchor'>('literal')

function applySelRegex(stepIdx: number, kind: 'identify' | 'version', setStep = false): void {
  const rsp = stepResps.value.find((r: any) => r.Index === stepIdx)
  const sel = stepSel[stepIdx]
  if (!rsp || !sel || sel.s < 0 || sel.e < sel.s) {
    $alert.warning(t('HostVuln.Test.GenRegexTitle'), t('HostVuln.Test.NoSelection'), 4000)
    return
  }
  const hex = String(rsp.Hex || '').replace(/\s+/g, '')
  let pat: string | null = null
  if (genMode.value === 'anchor') {
    const built = buildAnchorRegex(hex, sel.s, sel.e, kind === 'version')
    if (!built) {
      $alert.warning(t('HostVuln.Test.GenRegexTitle'), t('HostVuln.Test.GenModeNoPrintable'), 5000)
      return
    }
    pat = built.pattern // 捕获组已按 kind 包在泛化段上
  } else {
    const from = sel.s * 2, to = Math.min(sel.e + 1, hex.length / 2) * 2
    const seg = hex.slice(from, to)
    if (!seg) {
      $alert.warning(t('HostVuln.Test.GenRegexTitle'), t('HostVuln.Test.NoSelection'), 4000)
      return
    }
    pat = literalizeHexSeg(seg)
  }
  const scopeText = setStep ? t('HostVuln.Probe.MatchStepN', { n: stepIdx }) : t('HostVuln.Probe.MatchAll')
  if (kind === 'identify') {
    probe.value.Identify = pat
    if (setStep) probe.value.IdentifyStep = stepIdx
    $alert.info(t('HostVuln.Test.GenRegexTitle'),
      t('HostVuln.Test.RegexApplied', { field: t('HostVuln.Probe.Identify'), scope: scopeText }) + '：' + pat, 5000)
  } else {
    probe.value.VersionExtract = genMode.value === 'anchor' ? pat : '(' + pat + ')'
    if (setStep) probe.value.VersionStep = stepIdx
    $alert.info(t('HostVuln.Test.GenRegexTitle'),
      t('HostVuln.Test.RegexApplied', { field: t('HostVuln.Probe.VersionExtract'), scope: scopeText }) + '：' + pat, 5000)
  }
}

// ⚠️ tcpBus 是 fan-out：回调固定 6 参 (commStr1..4, source, data)，data 才是报文原文
// （Uint8Array/字符串），必须先 parseData 解码再取 CommandA。曾经只声明 1 个参数当
// 消息对象用（拿到的其实是 commStr1 字符串），msg.CommandA 永远是 undefined ——
// 探针实测回执永远匹配不上，「测试」下方永远不显示 Hex 结果（2026-10-26 修复）。
function onTcpMessage(_c1: string, _c2: string, _c3: string, _c4: string, _source: string, data: unknown): void {
  const msg: any = tcpBus.parseData(data)
  if (!msg || typeof msg !== 'object') return
  if (msg.CommandA === 'HostProbeTestResult') {
    testBusy.value = false
    testResult.value = msg.Data
  } else if (msg.CommandA === 'HostProbeTestErr') {
    testBusy.value = false
    const d = msg.Data as { Msg?: string } | undefined
    $alert.error(t('HostVuln.Test.Title'), d?.Msg || 'test failed', 5000)
  }
}

// ── CVE 规则 CSV 导入/导出（前端解析，格式：CVEId,MinVer,MaxVer,Level,Title,FixedHint）──
const csvFile = ref<HTMLInputElement | null>(null)

function importCsv(): void { csvFile.value?.click() }

function parseCsvLine(line: string): string[] {
  // 最小 CSV：双引号包裹 + 逗号分隔
  const out: string[] = []
  let cur = ''
  let inQ = false
  for (const ch of line) {
    if (ch === '"') { inQ = !inQ; continue }
    if (ch === ',' && !inQ) { out.push(cur.trim()); cur = ''; continue }
    cur += ch
  }
  out.push(cur.trim())
  return out
}

function onCsvFile(ev: Event): void {
  const input = ev.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  const reader = new FileReader()
  reader.onload = () => {
    const text = String(reader.result || '').replace(/^\uFEFF/, '')
    let rows: any[] = []
    if (file.name.toLowerCase().endsWith('.json')) {
      try {
        const arr = JSON.parse(text)
        if (Array.isArray(arr)) rows = arr
      } catch { /* 交给下方提示 */ }
    } else {
      const lines = text.split(/\r?\n/).filter(l => l.trim())
      for (const [idx, line] of lines.entries()) {
        const cols = parseCsvLine(line)
        if (idx === 0 && /cve/i.test(cols[0] || '') && !/^\d/.test(cols[0])) continue // 表头行
        rows.push({ CVEId: cols[0] || '', MinVer: cols[1] || '', MaxVer: cols[2] || '', Level: cols[3] || 'high', Title: cols[4] || '', FixedHint: cols[5] || '', Match: cols[6] || '' })
      }
    }
    rows = rows.filter(r => (r.CVEId || '').trim())
    if (!rows.length) {
      $alert.warning(t('HostVuln.Rules.ImportCsv'), t('HostVuln.Rules.ImportEmpty'), 5000)
      return
    }
    // 按 CVEId 去重：导入覆盖已有同号规则
    const map = new Map(rules.value.map((r: any) => [r.CVEId, r]))
    for (const r of rows) map.set(r.CVEId, r)
    props.VulnConf.HostRules = Array.from(map.values())
    $alert.info(t('HostVuln.Rules.ImportCsv'), t('HostVuln.Rules.ImportDone', { n: rows.length }), 4000)
  }
  reader.readAsText(file, 'utf-8')
}

function csvEscape(v: string): string {
  v = String(v ?? '')
  return /[",\n]/.test(v) ? '"' + v.replace(/"/g, '""') + '"' : v
}

function exportCsv(): void {
  const head = 'CVEId,MinVer,MaxVer,Level,Title,FixedHint,Match'
  const body = rules.value.map((r: any) => [r.CVEId, r.MinVer, r.MaxVer, r.Level, r.Title, r.FixedHint, r.Match].map(csvEscape).join(',')).join('\n')
  const blob = new Blob(['\uFEFF' + head + '\n' + body + '\n'], { type: 'text/csv;charset=utf-8' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = (props.VulnConf.VulnIde || 'host-vuln-rules') + '-cve-rules.csv'
  a.click()
  URL.revokeObjectURL(a.href)
}

onMounted(() => { unsubTcp = tcpBus.on('*', onTcpMessage) })
onUnmounted(() => { if (unsubTcp) { unsubTcp(); unsubTcp = null } })
</script>

<style scoped>
/* 毛玻璃（与主机扫描面板同款设计语言） */
.glass2 {
  background: rgba(127, 137, 158, 0.10);
  backdrop-filter: blur(14px) saturate(1.35);
  -webkit-backdrop-filter: blur(14px) saturate(1.35);
  border: 1px solid rgba(255, 255, 255, 0.22);
  box-shadow: 0 6px 22px rgba(15, 23, 42, 0.10), inset 0 1px 0 rgba(255, 255, 255, 0.18);
  border-radius: 12px;
}
.hvc-panel { height: 100%; overflow-y: auto; padding: 12px 14px; box-sizing: border-box; display: flex; flex-direction: column; gap: 12px; }
.hvc-actions { display: flex; gap: 8px; flex-wrap: wrap; }
.hvc-btn {
  display: inline-flex; align-items: center; gap: 5px; padding: 6px 14px; border-radius: 8px;
  border: 1px solid transparent; font-size: 12px; font-weight: 600; cursor: pointer; color: #fff;
  transition: all .2s;
}
.hvc-btn:disabled { opacity: .5; cursor: not-allowed; }
.hvc-btn-primary { background: linear-gradient(135deg, #3b82f6, #0ea5e9); }
.hvc-btn-success { background: linear-gradient(135deg, #10b981, #059669); }
.hvc-btn-warning  { background: linear-gradient(135deg, #f59e0b, #d97706); }
.hvc-btn-secondary { background: rgba(127,137,158,.25); color: inherit; border-color: rgba(127,137,158,.4); }
.hvc-btn-mini { padding: 2px 10px; font-size: 11px; background: rgba(127,137,158,.25); color: inherit; border-color: rgba(127,137,158,.4); }
.hvc-btn:not(:disabled):hover { transform: translateY(-1px); filter: brightness(1.06); }
.hvc-subtabs { display: flex; gap: 4px; padding: 4px; border-radius: 999px; width: fit-content; }
.hvc-subtab {
  border: none; background: transparent; color: inherit; padding: 5px 16px; border-radius: 999px;
  font-size: 12px; cursor: pointer; opacity: .75; display: inline-flex; align-items: center; gap: 5px;
}
.hvc-subtab.active { background: linear-gradient(135deg, rgba(59,130,246,.85), rgba(14,165,233,.85)); color: #fff; opacity: 1; }
.hvc-body { flex: 1; display: flex; flex-direction: column; gap: 12px; min-height: 0; }
.hvc-tab-body { display: flex; flex-direction: column; gap: 12px; }
.hvc-card { padding: 12px 14px; }
.hvc-card-head { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; font-size: 13px; font-weight: 700; }
.hvc-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 10px; }
.hvc-field { display: flex; flex-direction: column; gap: 4px; }
.hvc-field-wide { grid-column: span 2; }
.hvc-field label { font-size: 11px; opacity: .75; display: inline-flex; align-items: center; gap: 4px; }
.hvc-input {
  padding: 6px 9px; border-radius: 7px; border: 1px solid rgba(127,137,158,.35);
  background: rgba(255,255,255,.5); color: inherit; font-size: 12px; outline: none; box-sizing: border-box;
}
.hvc-input:focus { border-color: rgba(59,130,246,.65); box-shadow: 0 0 0 3px rgba(59,130,246,.15); }
.hvc-mono { font-family: monospace; }
.hvc-sm { padding: 4px 7px; font-size: 11px; width: 100%; }
.hvc-step { padding: 8px 10px; margin-bottom: 8px; }
.hvc-step-head { display: flex; justify-content: space-between; align-items: center; margin-bottom: 6px; }
.hvc-x { border: none; background: transparent; color: #dc2626; font-size: 15px; cursor: pointer; opacity: .6; }
.hvc-x:hover { opacity: 1; }
.hvc-chip {
  display: inline-flex; align-items: center; padding: 1px 8px; border-radius: 999px; font-size: 10px;
  font-weight: 600; border: 1px solid rgba(127,137,158,.3); background: rgba(127,137,158,.12);
}
.hvc-chip.ok { background: rgba(16,185,129,.14); border-color: rgba(16,185,129,.4); color: #059669; }
.hvc-chip.bad { background: rgba(239,68,68,.12); border-color: rgba(239,68,68,.4); color: #dc2626; }
.hvc-chip.ver { background: rgba(59,130,246,.12); border-color: rgba(59,130,246,.4); color: #2563eb; }
.hvc-empty { font-size: 12px; opacity: .55; padding: 10px 4px; }
.hvc-test-row { display: flex; gap: 8px; flex-wrap: wrap; }
.hvc-test-row .hvc-input { flex: 1; min-width: 160px; }
.hvc-test-result { margin-top: 10px; padding: 10px 12px; display: flex; flex-direction: column; gap: 6px; }
.hvc-tr-line { display: flex; gap: 6px; flex-wrap: wrap; align-items: center; }
.hvc-tr-err { font-size: 11px; color: #dc2626; }
.hvc-tr-raw {
  font-size: 11px; max-height: 140px; overflow: auto; white-space: pre-wrap; word-break: break-all;
  padding: 6px 8px; border-radius: 6px; background: rgba(15,23,42,.08);
}
.hvc-tr-rules { display: flex; gap: 5px; flex-wrap: wrap; }
/* ── 2026-10-25：正则+匹配范围组合行 / SendHex 多行与 Hex 视图 / 分步响应 ── */
.hvc-regex-row { display: flex; gap: 6px; align-items: stretch; }
.hvc-regex-row .hvc-input:first-child { flex: 1; min-width: 0; }
.hvc-scope-sel { width: 130px; flex-shrink: 0; }
.hvc-step-tools { display: inline-flex; gap: 6px; align-items: center; }
/* 2026-11-07 SSH 方言：步骤类型下拉（head 内固定宽度，不随网格伸缩） */
.hvc-step-kind { width: 128px; padding: 3px 7px; font-size: 11px; flex-shrink: 0; }
.hvc-btn.is-on { background: linear-gradient(135deg, rgba(59,130,246,.85), rgba(14,165,233,.85)); color: #fff; }
.hvc-hexarea {
  min-height: 64px; max-height: 160px; resize: vertical; line-height: 1.5;
  font-family: monospace; word-break: break-all; white-space: pre;
}
.hvc-hexeditor-box { height: 180px; position: relative; border-radius: 7px; overflow: hidden; border: 1px solid rgba(127,137,158,.35); }
.hvc-field-full { grid-column: 1 / -1; }
.hvc-stepresps { display: flex; flex-direction: column; gap: 8px; }
.hvc-stepresp-head { font-size: 12px; font-weight: 700; display: inline-flex; align-items: center; gap: 6px; }
.hvc-stepresp { padding: 8px 10px; display: flex; flex-direction: column; gap: 6px; }
.hvc-stepresp-bar { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.hvc-stepresp-len { font-size: 11px; opacity: .7; }
.hvc-stepresp-sel { font-size: 11px; color: #2563eb; font-family: monospace; }
.hvc-stepresp-actions { margin-left: auto; display: inline-flex; gap: 5px; flex-wrap: wrap; }
.hvc-genmode { width: 96px; padding: 2px 6px; font-size: 11px; flex-shrink: 0; }
.hvc-stepresp-text {
  font-size: 11px; max-height: 60px; overflow: auto; white-space: pre-wrap; word-break: break-all;
  padding: 4px 8px; border-radius: 6px; background: rgba(15,23,42,.08);
}
.hvc-stepresp-hex { height: 170px; position: relative; border-radius: 7px; overflow: hidden; border: 1px solid rgba(127,137,158,.3); }
.hvc-stepresp-noresp { font-size: 11px; opacity: .55; padding: 6px 8px; border-radius: 6px; background: rgba(15,23,42,.06); }
/* ── HEX 报文面板（2026-10-31）：仿数据包重放的 Hex 视图 ── */
.hvc-hex-scope { width: auto; min-width: 150px; margin-left: auto; font-weight: 400; }
.hvc-hex-sec { margin-bottom: 10px; }
.hvc-hex-sec:last-child { margin-bottom: 0; }
.hvc-hex-sec-label { display: flex; align-items: center; gap: 8px; font-size: 11.5px; font-weight: 600; opacity: .8; margin-bottom: 5px; }
.hvc-hex-len { font-size: 11px; font-weight: 400; opacity: .7; }
.hvc-hex-box { height: 220px; border-radius: 7px; overflow: hidden; border: 1px solid rgba(127,137,158,.3); }
.hvc-hex-box-tall { height: 300px; }
.hvc-hex-nosent { font-size: 11px; opacity: .55; padding: 8px 10px; border-radius: 6px; background: rgba(15,23,42,.06); }
.hvc-table { width: 100%; border-collapse: collapse; font-size: 11px; }
.hvc-table th { text-align: left; padding: 5px 6px; font-size: 11px; opacity: .7; position: sticky; top: 0; background: rgba(127,137,158,.15); }
.hvc-table td { padding: 3px 6px; border-top: 1px solid rgba(127,137,158,.18); }
</style>
