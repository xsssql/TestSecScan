<template>
  <div class="mcp-panel">
    <!-- ══════════ 概览条（常驻，任何页签都可见服务健康度） ══════════ -->
    <div class="mcp-hero" :class="healthClass">
      <div class="mcp-hero-main">
        <span class="mcp-hero-dot"></span>
        <div class="mcp-hero-text">
          <div class="mcp-hero-title">{{ healthText }}</div>
          <div class="mcp-hero-sub">{{ healthSub }}</div>
        </div>
      </div>
      <div class="mcp-hero-actions">
        <button class="btn btn-sm btn-outline-primary" :disabled="refreshing" @click="refreshAll">
          <span v-if="refreshing" class="mcp-spinner dark"></span>
          {{ $t('MCP.Panel.Refresh') }}
        </button>
        <button v-if="status.Restarting" class="btn btn-sm btn-outline-warning" disabled>
          <span class="mcp-spinner dark"></span>
          {{ $t('MCP.Panel.Restarting') }}
        </button>
      </div>
    </div>

    <!-- HTTP 明文监听启动失败告警（bind 失败原因直出，如 :8080 被外部程序占用）；
         MCP 本身仍经 HTTPS 正常服务，故仅告警不阻断，提示用户改用 HTTPS 端点或换端口 -->
    <div v-if="plainListenError" class="mcp-note warn mcp-plain-warn">
      <b>{{ $t('MCP.Panel.PlainFailTitle') }}<HintIcon :text="$t('MCP.Panel.PlainFailHint')"/></b>
      <span class="mcp-note-detail"><code>{{ plainListenError }}</code></span>
    </div>

    <!-- ══════════ 页签（2026-10-09：改用与其他功能一致的按钮式页签：
         `.nav.nav-tabs` + `.btn` + `btn-primary`/`btn-outline-primary`，见 ScanLog.vue）══════════ -->
    <ul class="nav nav-tabs mcp-tabs">
      <li v-for="tb in tabs" :key="tb.key" class="nav-item">
        <button
            class="btn"
            :class="{ 'btn-primary': tab === tb.key, 'btn-outline-primary': tab !== tb.key }"
            @click="switchTab(tb.key)">
          {{ $t(tb.label) }}
          <span v-if="tb.badge !== null" class="mcp-tab-badge">{{ tb.badge }}</span>
        </button>
      </li>
    </ul>

    <!-- ══════════ Tab：服务 ══════════ -->
    <div v-show="tab === 'service'" class="mcp-tab-body">
      <div class="mcp-card">
        <div class="mcp-card-header">
          <span>{{ $t('MCP.Panel.Status') }}</span>
          <span class="mcp-state" :class="status.Running ? 'on' : 'off'">
            {{ status.Running ? $t('MCP.Panel.Running') : $t('MCP.Panel.Stopped') }}
          </span>
        </div>
        <div class="mcp-card-body">
          <div class="mcp-row">
            <label class="form-check form-switch mcp-switch-label">
              <input class="form-check-input" type="checkbox" v-model="form.Enabled"/>
              <span class="form-check-label">{{ $t('MCP.Panel.Enabled') }}</span>
            </label>
            <HintIcon :text="$t('MCP.Panel.EnabledHint')"/>
          </div>

          <div class="mcp-kv-grid">
            <div class="mcp-kv">
              <span class="mcp-kv-label">{{ $t('MCP.Panel.Endpoint') }}</span>
              <span class="mcp-kv-value">
                <code class="mcp-endpoint">{{ endpointUrl }}</code>
                <button class="btn btn-sm btn-outline-primary mcp-mini-btn" @click="copyText(endpointUrl)">
                  {{ $t('MCP.Panel.Copy') }}
                </button>
              </span>
            </div>
            <div class="mcp-kv">
              <span class="mcp-kv-label">{{ $t('MCP.Panel.Transport') }}</span>
              <span class="mcp-kv-value">
                <code class="mcp-chip">{{ $t('MCP.Panel.TransportValue') }}</code>
                <span class="mcp-hint-inline">{{ $t('MCP.Panel.SseState') }}:
                  {{ status.SseEnabled === false ? $t('MCP.Panel.SseOff') : $t('MCP.Panel.SseOn') }}
                </span>
              </span>
            </div>
            <div class="mcp-kv">
              <span class="mcp-kv-label">{{ $t('MCP.Panel.ServerName') }}</span>
              <span class="mcp-kv-value"><code class="mcp-chip">{{ status.ServerName || form.ServerName }}</code></span>
            </div>
            <div class="mcp-kv">
              <span class="mcp-kv-label">{{ $t('MCP.Panel.ProtocolVersion') }}</span>
              <span class="mcp-kv-value"><code class="mcp-chip">{{ latestProtocol }}</code></span>
            </div>
          </div>

          <div class="mcp-stat-row">
            <div class="mcp-stat">
              <div class="mcp-stat-num">{{ status.Sessions ?? 0 }}</div>
              <div class="mcp-stat-label">{{ $t('MCP.Panel.Sessions') }}</div>
            </div>
            <div class="mcp-stat">
              <div class="mcp-stat-num">{{ enabledToolCount }}</div>
              <div class="mcp-stat-label">{{ $t('MCP.Panel.ToolsEnabled') }}</div>
            </div>
            <div class="mcp-stat">
              <div class="mcp-stat-num">{{ totalToolCount }}</div>
              <div class="mcp-stat-label">{{ $t('MCP.Panel.ToolsTotal') }}</div>
            </div>
            <div class="mcp-stat">
              <div class="mcp-stat-num">{{ toolDomains.length }}</div>
              <div class="mcp-stat-label">{{ $t('MCP.Panel.ToolDomains') }}</div>
            </div>
          </div>

          <div class="mcp-note" :class="apiEnabled ? 'ok' : 'warn'">
            <b>{{ $t('MCP.Panel.ApiState') }}:</b>
            {{ apiEnabled ? $t('MCP.Panel.ApiStateOn') : $t('MCP.Panel.ApiStateOff') }}
            <HintIcon :text="$t('MCP.Panel.SchemeHint')"/>
          </div>
        </div>
      </div>

      <div class="mcp-card">
        <div class="mcp-card-header">{{ $t('MCP.Panel.Advanced') }}</div>
        <div class="mcp-card-body">
          <div class="mcp-form-grid">
            <label class="mcp-field">
              <span class="mcp-field-label">{{ $t('MCP.Panel.Path') }}<HintIcon :text="$t('MCP.Panel.PathHint')"/></span>
              <input class="form-control form-control-sm" v-model.trim="form.Path" placeholder="/mcp"/>
            </label>
            <label class="mcp-field">
              <span class="mcp-field-label">{{ $t('MCP.Panel.MaxSessions') }}<HintIcon :text="$t('MCP.Panel.MaxSessionsHint')"/></span>
              <input class="form-control form-control-sm" type="number" min="0" v-model.number="form.MaxSessions"/>
            </label>
            <label class="mcp-field">
              <span class="mcp-field-label">{{ $t('MCP.Panel.SessionTTL') }}<HintIcon :text="$t('MCP.Panel.SessionTTLHint')"/></span>
              <input class="form-control form-control-sm" type="number" min="0" v-model.number="form.SessionTTL"/>
            </label>
            <label class="mcp-field">
              <span class="mcp-field-label">{{ $t('MCP.Panel.CallTimeout') }}<HintIcon :text="$t('MCP.Panel.CallTimeoutHint')"/></span>
              <input class="form-control form-control-sm" type="number" min="1" v-model.number="form.CallTimeout"/>
            </label>
            <label class="mcp-field">
              <span class="mcp-field-label">{{ $t('MCP.Panel.MaxItems') }}<HintIcon :text="$t('MCP.Panel.MaxItemsHint')"/></span>
              <input class="form-control form-control-sm" type="number" min="0" v-model.number="form.MaxItems"/>
            </label>
            <label class="mcp-field">
              <span class="mcp-field-label">{{ $t('MCP.Panel.SseKeepAlive') }}<HintIcon :text="$t('MCP.Panel.SseKeepAliveHint')"/></span>
              <input class="form-control form-control-sm" type="number" min="0" v-model.number="form.SseKeepAlive"/>
            </label>
          </div>

          <div class="mcp-switch-list">
            <span class="mcp-switch-item">
              <label class="form-check form-switch mcp-switch-label">
                <input class="form-check-input" type="checkbox" v-model="form.RequireMcpPerm"/>
                <span class="form-check-label">{{ $t('MCP.Panel.RequireMcpPerm') }}</span>
              </label>
              <HintIcon :text="$t('MCP.Panel.RequireMcpPermHint')"/>
            </span>
            <span class="mcp-switch-item">
              <label class="form-check form-switch mcp-switch-label">
                <input class="form-check-input" type="checkbox" v-model="form.SseEnabled"/>
                <span class="form-check-label">{{ $t('MCP.Panel.SseEnabled') }}</span>
              </label>
              <HintIcon :text="$t('MCP.Panel.SseEnabledHint')"/>
            </span>
            <span class="mcp-switch-item">
              <label class="form-check form-switch mcp-switch-label">
                <input class="form-check-input" type="checkbox" v-model="form.AuditArgs"/>
                <span class="form-check-label">{{ $t('MCP.Panel.AuditArgs') }}</span>
              </label>
              <HintIcon :text="$t('MCP.Panel.AuditArgsHint')"/>
            </span>
          </div>

          <div class="mcp-save-bar">
            <button class="btn btn-sm btn-primary" :disabled="saving" @click="saveConfig">
              <span v-if="saving" class="mcp-spinner"></span>
              {{ saving ? $t('MCP.Panel.Saving') : $t('MCP.Panel.Save') }}
            </button>
            <HintIcon :text="$t('MCP.Panel.SaveHint')"/>
          </div>
        </div>
      </div>
    </div>

    <!-- ══════════ Tab：工具 ══════════ -->
    <div v-show="tab === 'tools'" class="mcp-tab-body">
      <!-- MITM 调试监听（2026-11-07）：独立调试端口，实时捕获 / 拦截挂起 / 修改请求响应 / 放行丢弃。
           与 MCP mitm.* 工具同后端（McpMitmControl），AI 调试与人工调试共享同一会话。 -->
      <div class="mcp-card mcp-mitm-card">
        <div class="mcp-card-header">
          <span>{{ $t('MCP.Mitm.Title') }}<HintIcon :text="$t('MCP.Mitm.Hint')"/></span>
          <span class="mcp-tag" :class="mitmListening ? 'safe' : 'off'">
            {{ mitmListening ? $t('MCP.Mitm.Listening') : $t('MCP.Mitm.NotListening') }}
          </span>
          <div class="mcp-header-actions">
            <template v-if="!mitmListening">
              <input v-model.trim="mitmForm.mitmPort" class="form-control form-control-sm mcp-mitm-port"
                     :placeholder="'8891'" :title="$t('MCP.Mitm.MitmPort')"/>
              <input v-model.trim="mitmForm.controllerPort" class="form-control form-control-sm mcp-mitm-port"
                     :placeholder="'8899'" :title="$t('MCP.Mitm.CtlPort')"/>
              <button class="btn btn-sm mcp-mitm-btn start" :disabled="mitmBusy" @click="mitmStart">
                {{ $t('MCP.Mitm.Start') }}
              </button>
            </template>
            <button v-else class="btn btn-sm mcp-mitm-btn stop" :disabled="mitmBusy" @click="mitmStop">
              {{ $t('MCP.Mitm.Stop') }}
            </button>
          </div>
        </div>
        <div class="mcp-card-body mcp-mitm-body">
          <!-- 状态行 -->
          <div v-if="mitmListening" class="mcp-mitm-status">
            <span class="mcp-tag safe" :title="mitmSession.NodeUUID">{{ mitmSession.NodeUUID || '-' }}</span>
            <span class="mcp-mitm-kv">{{ $t('MCP.Mitm.MitmPort') }}: <code>{{ mitmSession.MitmPort || '-' }}</code></span>
            <span class="mcp-mitm-kv">{{ $t('MCP.Mitm.CtlPort') }}: <code>{{ mitmSession.CtlPort || '-' }}</code></span>
            <span class="mcp-mitm-kv">{{ $t('MCP.Mitm.TrafficCount') }}: <code>{{ mitmTrafficRows.length }}</code></span>
            <span class="mcp-mitm-kv">{{ $t('MCP.Mitm.Pending') }}: <code>{{ mitmPending.length }}</code></span>
            <span class="mcp-mitm-hint" :title="$t('MCP.Mitm.ProxyHintFull')">{{ $t('MCP.Mitm.ProxyHint') }}</span>
          </div>
          <!-- 拦截开关行 -->
          <div v-if="mitmListening" class="mcp-mitm-intercept-row">
            <label class="form-check form-switch mcp-switch-label">
              <input class="form-check-input" type="checkbox" :checked="mitmInterceptOn"
                     @change="mitmToggleIntercept($event.target.checked)"/>
              <span>{{ $t('MCP.Mitm.Intercept') }}</span>
            </label>
            <template v-if="mitmInterceptOn">
              <label class="form-check form-switch mcp-switch-label">
                <input class="form-check-input" type="checkbox" v-model="mitmCapReq" @change="mitmApplyCapture"/>
                <span>{{ $t('MCP.Mitm.CaptureReq') }}</span>
              </label>
              <label class="form-check form-switch mcp-switch-label">
                <input class="form-check-input" type="checkbox" v-model="mitmCapResp" @change="mitmApplyCapture"/>
                <span>{{ $t('MCP.Mitm.CaptureResp') }}</span>
              </label>
            </template>
          </div>
          <!-- 挂起拦截队列（选中即可编辑请求/响应报文） -->
          <template v-if="mitmPending.length">
            <div class="mcp-mitm-sec-title">{{ $t('MCP.Mitm.PendingQueue') }}（{{ mitmPending.length }}）<HintIcon :text="$t('MCP.Mitm.PendingHint')"/></div>
            <div v-for="row in mitmPending" :key="row.FlowId + row.Direction"
                 class="mcp-mitm-pend-row"
                 :class="{ sel: mitmSel && mitmSel.FlowId === row.FlowId && mitmSel.Direction === row.Direction }"
                 @click="mitmSelectPending(row)">
              <span class="mcp-tag" :class="row.Direction === 'request' ? 'safe' : 'resp'">{{ row.Direction }}</span>
              <code class="mcp-mitm-method">{{ row.Method }}</code>
              <span class="mcp-mitm-url" :title="row.URL">{{ row.URL }}</span>
              <span v-if="row.StatusCode" class="mcp-mitm-code">{{ row.StatusCode }}</span>
            </div>
            <div v-if="mitmSel" class="mcp-mitm-edit">
              <div class="mcp-mitm-edit-row">
                <span class="mcp-mitm-edit-label">{{ $t('MCP.Mitm.ReqPacket') }}</span>
                <textarea v-model="mitmEditReq" class="mcp-mitm-editor" rows="7" spellcheck="false"></textarea>
              </div>
              <div v-if="mitmSel.Direction === 'response'" class="mcp-mitm-edit-row">
                <span class="mcp-mitm-edit-label">{{ $t('MCP.Mitm.RespPacket') }}</span>
                <textarea v-model="mitmEditResp" class="mcp-mitm-editor" rows="7" spellcheck="false"></textarea>
              </div>
              <div v-if="mitmSel.Direction === 'request'" class="mcp-mitm-override">
                <input v-model.trim="mitmEditHost" class="form-control form-control-sm"
                       :placeholder="$t('MCP.Mitm.NewHostPh')" :title="$t('MCP.Mitm.NewHostPh')"/>
                <select v-model="mitmEditScheme" class="form-control form-control-sm" :title="$t('MCP.Mitm.SchemeKeep')">
                  <option value="">{{ $t('MCP.Mitm.SchemeKeep') }}</option>
                  <option value="HTTP">HTTP</option>
                  <option value="HTTPS">HTTPS</option>
                </select>
              </div>
              <div class="mcp-mitm-actions">
                <button class="btn btn-sm btn-primary" @click="mitmForward(true)">{{ $t('MCP.Mitm.ForwardModified') }}</button>
                <button class="btn btn-sm btn-outline-primary" @click="mitmForward(false)">{{ $t('MCP.Mitm.ForwardRaw') }}</button>
                <button class="btn btn-sm btn-outline-danger" @click="mitmDrop">{{ $t('MCP.Mitm.Drop') }}</button>
              </div>
            </div>
          </template>
          <!-- 实时流量表 -->
          <div class="mcp-mitm-sec-title">{{ $t('MCP.Mitm.Traffic') }}（{{ mitmTrafficRows.length }}）</div>
          <div class="mcp-mitm-table-wrap">
            <table class="table table-sm mcp-mitm-table">
              <thead>
                <tr>
                  <th>{{ $t('MCP.Mitm.ColTime') }}</th>
                  <th>Method</th>
                  <th>URL</th>
                  <th>Status</th>
                  <th>{{ $t('MCP.Mitm.ColSize') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="r in mitmTrafficRows" :key="r.IdeTraffic">
                  <td class="mcp-mitm-time">{{ fmtMitmTime(r.RequestAt) }}</td>
                  <td><code class="mcp-mitm-method">{{ r.Method }}</code></td>
                  <td class="mcp-mitm-url" :title="r.URL">{{ r.URL || r.Domain }}</td>
                  <td>{{ r.StatusCode || '-' }}</td>
                  <td>{{ (r.ResponseLength || r.RequestLength || 0) }}K</td>
                </tr>
                <tr v-if="!mitmTrafficRows.length">
                  <td colspan="5" class="mcp-empty">{{ $t('MCP.Mitm.NoTraffic') }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <div class="mcp-card">
        <div class="mcp-card-header">
          <span>{{ $t('MCP.Panel.TabTools') }}<HintIcon :text="$t('MCP.Panel.ToolsSaveHint')"/></span>
          <div class="mcp-header-actions">
            <input class="form-control form-control-sm mcp-search" v-model.trim="toolFilter"
                   :placeholder="$t('MCP.Panel.SearchTool')"/>
            <button class="btn btn-sm btn-outline-primary" @click="loadTools">{{ $t('MCP.Panel.Refresh') }}</button>
            <button class="btn btn-sm btn-primary" :disabled="savingTools" @click="saveTools">
              {{ savingTools ? $t('MCP.Panel.Saving') : $t('MCP.Panel.SaveTools') }}
            </button>
          </div>
        </div>
        <div class="mcp-card-body">
          <div v-if="filteredDomains.length === 0" class="mcp-empty">{{ $t('MCP.Panel.NoTools') }}</div>

          <div v-for="d in filteredDomains" :key="d.Domain" class="mcp-domain">
            <div class="mcp-domain-header">
              <label class="form-check form-switch mcp-switch-label">
                <input class="form-check-input" type="checkbox"
                       :checked="!d.Disabled" @change="toggleDomain(d, $event.target.checked)"/>
                <code class="mcp-domain-name">{{ d.Domain }}</code>
              </label>
              <span class="mcp-domain-count">{{ d.EnabledCount || 0 }}/{{ d.Count }} {{ $t('MCP.Panel.ToolEnabled') }}</span>
              <span v-if="d.Disabled" class="badge mcp-badge off">{{ $t('MCP.Panel.DomainDisabled') }}</span>
              <div class="mcp-domain-spacer"></div>
              <HintIcon :text="$t('MCP.Panel.ToggleDomainHint')"/>
            </div>

            <div class="mcp-tool-list">
              <div v-for="t in d.Tools" :key="t.Name" class="mcp-tool-item" :class="{ off: !isToolEnabled(t, d) }">
                <div class="mcp-tool-head">
                  <label class="form-check form-switch mcp-switch-label">
                    <input class="form-check-input" type="checkbox"
                           :disabled="d.Disabled"
                           :checked="isToolEnabled(t, d)"
                           @change="toggleTool(t.Name, d, $event.target.checked)"/>
                  </label>
                  <code class="mcp-tool-name">{{ t.Name }}</code>
                  <span class="mcp-tool-title">{{ t.Title }}</span>
                  <span class="mcp-tag" :class="permClass(t.PermCode)">{{ permLabel(t.PermCode) }}</span>
                  <span v-if="t.Destructive" class="mcp-tag danger">{{ $t('MCP.Panel.TagDestructive') }}</span>
                  <span v-else-if="t.ReadOnly" class="mcp-tag safe">{{ $t('MCP.Panel.TagReadOnly') }}</span>
                  <div class="mcp-tool-spacer"></div>
                  <button class="mcp-link-btn" @click="toggleDetail(t.Name)">
                    {{ expandedTools.has(t.Name) ? $t('MCP.Panel.Collapse') : $t('MCP.Panel.Detail') }}
                  </button>
                </div>

                <!-- 工具描述常显（不展开详情也能看到每个工具的用途；悬停显示全文） -->
                <div v-if="t.Description" class="mcp-tool-desc" :title="t.Description">{{ t.Description }}</div>

                <div v-if="expandedTools.has(t.Name)" class="mcp-tool-detail">
                  <div class="mcp-detail-desc">{{ t.Description }}</div>
                  <div class="mcp-detail-sec">
                    <span class="mcp-detail-label">{{ $t('MCP.Panel.ParamSchema') }}</span>
                    <table class="table table-sm mcp-param-table" v-if="paramRows(t).length">
                      <thead>
                      <tr>
                        <th>{{ $t('MCP.Panel.ParamName') }}</th>
                        <th>{{ $t('MCP.Panel.ParamType') }}</th>
                        <th>{{ $t('MCP.Panel.ParamRequired') }}</th>
                        <th>{{ $t('MCP.Panel.ParamDesc') }}</th>
                      </tr>
                      </thead>
                      <tbody>
                      <tr v-for="p in paramRows(t)" :key="p.name">
                        <td><code>{{ p.name }}</code></td>
                        <td><span class="mcp-param-type">{{ p.type }}</span></td>
                        <td>
                          <span v-if="p.required" class="mcp-tag danger">{{ $t('MCP.Panel.Required') }}</span>
                          <span v-else class="mcp-tag plain">{{ $t('MCP.Panel.Optional') }}</span>
                        </td>
                        <td class="mcp-param-desc">
                          {{ p.desc }}
                          <span v-if="p.enum" class="mcp-param-enum">（{{ p.enum.join(' / ') }}）</span>
                        </td>
                      </tr>
                      </tbody>
                    </table>
                    <div v-else class="mcp-hint">{{ $t('MCP.Panel.NoParams') }}</div>
                  </div>
                  <div class="mcp-detail-sec">
                    <span class="mcp-detail-label">{{ $t('MCP.Panel.RawSchema') }}</span>
                    <pre class="mcp-code mcp-code-sm">{{ prettySchema(t) }}</pre>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ══════════ Tab：提示词 ══════════ -->
    <div v-show="tab === 'prompts'" class="mcp-tab-body">
      <div class="mcp-card">
        <div class="mcp-card-header">
          <span>{{ $t('MCP.Panel.PromptList') }}<HintIcon :text="$t('MCP.Panel.PromptIntro')"/></span>
          <button class="btn btn-sm btn-outline-primary" @click="loadPrompts">{{ $t('MCP.Panel.Refresh') }}</button>
        </div>
        <div class="mcp-card-body">
          <div v-if="prompts.length === 0" class="mcp-empty">{{ $t('MCP.Panel.NoPrompts') }}</div>

          <div v-for="p in prompts" :key="p.Name" class="mcp-prompt-item">
            <div class="mcp-prompt-head">
              <code class="mcp-prompt-name">{{ p.Name }}</code>
              <span class="mcp-prompt-desc">{{ p.Description }}</span>
              <button class="mcp-link-btn" @click="copyPromptCall(p)">{{ $t('MCP.Panel.Copy') }}</button>
            </div>
            <div class="mcp-prompt-args" v-if="p.Args && p.Args.length">
              <span class="mcp-detail-label">{{ $t('MCP.Panel.PromptArgs') }}</span>
              <div class="mcp-arg-chips">
                <span v-for="a in p.Args" :key="a.Name" class="mcp-arg-chip" :class="{ required: a.Required }">
                  <code>{{ a.Name }}</code>
                  <span class="mcp-arg-desc">{{ a.Description }}</span>
                  <span v-if="a.Required" class="mcp-arg-star">*</span>
                </span>
              </div>
            </div>
          </div>

          <div class="mcp-code-block">
            <div class="mcp-code-title">{{ $t('MCP.Panel.PromptCallSample') }}</div>
            <pre class="mcp-code">{{ promptSample }}</pre>
          </div>
        </div>
      </div>
    </div>

    <!-- ══════════ Tab：资源 ══════════ -->
    <div v-show="tab === 'resources'" class="mcp-tab-body">
      <div class="mcp-card">
        <div class="mcp-card-header">
          <span>{{ $t('MCP.Panel.ResourceList') }}<HintIcon :text="$t('MCP.Panel.ResourceIntro')"/></span>
          <button class="btn btn-sm btn-outline-primary" @click="loadResources">{{ $t('MCP.Panel.Refresh') }}</button>
        </div>
        <div class="mcp-card-body">
          <div v-if="resources.length === 0" class="mcp-empty">{{ $t('MCP.Panel.NoResources') }}</div>
          <table class="table table-sm mcp-table" v-else>
            <thead>
            <tr>
              <th>{{ $t('MCP.Panel.ResUri') }}</th>
              <th>{{ $t('MCP.Panel.ResName') }}</th>
              <th>{{ $t('MCP.Panel.ResDesc') }}</th>
              <th>{{ $t('MCP.Panel.ResType') }}</th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="r in resources" :key="r.URI">
              <td><code class="mcp-uri">{{ r.URI }}</code></td>
              <td>{{ r.Name }}</td>
              <td class="mcp-param-desc">{{ r.Description }}</td>
              <td>
                <span class="mcp-tag" :class="r.Template ? 'warn' : 'plain'">
                  {{ r.Template ? $t('MCP.Panel.ResTemplate') : $t('MCP.Panel.ResStatic') }}
                </span>
              </td>
            </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- ══════════ Tab：会话 ══════════ -->
    <div v-show="tab === 'sessions'" class="mcp-tab-body">
      <div class="mcp-card">
        <div class="mcp-card-header">
          <span>{{ $t('MCP.Panel.SessionList') }}</span>
          <div class="mcp-header-actions">
            <button class="btn btn-sm btn-outline-primary" @click="loadSessions">{{ $t('MCP.Panel.Refresh') }}</button>
          </div>
        </div>
        <div class="mcp-card-body">
          <table class="table table-sm mcp-table">
            <thead>
            <tr>
              <th>{{ $t('MCP.Panel.Client') }}</th>
              <th>{{ $t('MCP.Panel.Protocol') }}</th>
              <th>{{ $t('MCP.Panel.ConnectedAt') }}</th>
              <th>{{ $t('MCP.Panel.LastActive') }}</th>
              <th>{{ $t('MCP.Panel.Calls') }}</th>
              <th></th>
            </tr>
            </thead>
            <tbody>
            <tr v-if="sessions.length === 0">
              <td colspan="6" class="mcp-empty">{{ $t('MCP.Panel.NoSessions') }}</td>
            </tr>
            <tr v-for="s in sessions" :key="s.id">
              <td>
                <div>{{ s.client }} {{ s.clientVersion }}</div>
                <div class="mcp-session-id">{{ virtualIdOf(s.id) }}</div>
              </td>
              <td>{{ s.protocol }}</td>
              <td>{{ s.createdAt }}</td>
              <td>{{ s.lastActive }}</td>
              <td>{{ s.calls }}</td>
              <td>
                <button class="btn btn-sm btn-outline-danger" @click="kickSession(s.id)">{{ $t('MCP.Panel.Kick') }}</button>
              </td>
            </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- ══════════ Tab：历史调用（2026-11-07，用户需求：MCP 溯源——记录每次工具调用的
         工具/参数/结果；支持搜索 / 勾选删除 / 清空全部 / 按天自动清理）
         2026-11-10 改版（用户需求）：① 结论徽章配色固定（原 bg-success 等-bootstrap
         类在自绘主题下无样式，文字看不清）；② 新增「名称」列（工具的实际名称，
         来自工具页签元数据 Title）；③ 详情改为**底部面板**：请求/响应两个 Tab +
         数据包高亮代码框 + JSON 格式化/压缩按钮；④ 列表与详情之间可拖动调高。 ══════════ -->
    <div v-show="tab === 'calls'" class="mcp-tab-body mcp-calls-body">
      <div class="mcp-card mcp-calls-list-card">
        <div class="mcp-card-header">
          <span>{{ $t('MCP.Panel.CallsList') }}</span>
          <div class="mcp-header-actions">
            <input class="form-control form-control-sm mcp-search" v-model.trim="callFilter"
                   :placeholder="$t('MCP.Panel.SearchCalls')" @keyup.enter="loadCalls(1)" />
            <button class="btn btn-sm btn-outline-primary" @click="loadCalls(1)">{{ $t('MCP.Panel.Search') }}</button>
            <button class="btn btn-sm btn-outline-primary" @click="loadCalls()">{{ $t('MCP.Panel.Refresh') }}</button>
            <button class="btn btn-sm btn-outline-danger" :disabled="callSelectedIds.length === 0" @click="deleteSelectedCalls">
              {{ $t('MCP.Panel.DeleteSelected') }}<template v-if="callSelectedIds.length"> ({{ callSelectedIds.length }})</template>
            </button>
            <button class="btn btn-sm btn-outline-danger" @click="clearAllCalls">{{ $t('MCP.Panel.ClearAll') }}</button>
          </div>
        </div>
        <div class="mcp-card-body mcp-calls-list-body">
          <!-- 自动清理设置 -->
          <div class="mcp-calllog-config">
            <label class="form-check form-switch mcp-switch-label">
              <input class="form-check-input" type="checkbox" :checked="callLogEnabled"
                     @change="saveCallLogConfig($event.target.checked, callLogDaysDraft)" />
              <span>{{ $t('MCP.Panel.CallLogEnable') }}</span>
            </label>
            <span class="mcp-calllog-days">
              {{ $t('MCP.Panel.CallLogDays') }}
              <input type="number" class="form-control form-control-sm mcp-days-input" min="0" max="3650"
                     v-model.number="callLogDaysDraft" @change="saveCallLogConfig(callLogEnabled, callLogDaysDraft)" />
              {{ $t('MCP.Panel.DaysUnit') }}
              <span class="mcp-calllog-tip">{{ $t('MCP.Panel.CallLogDaysTip') }}</span>
            </span>
          </div>

          <table class="table table-sm mcp-table">
            <thead>
            <tr>
              <th style="width:32px"><input type="checkbox" :checked="allCallsSelected" @change="toggleAllCalls($event.target.checked)" /></th>
              <th style="width:150px">{{ $t('MCP.Panel.CallTime') }}</th>
              <th>{{ $t('MCP.Panel.CallTool') }}</th>
              <th>{{ $t('MCP.Panel.CallName') }}</th>
              <th>{{ $t('MCP.Panel.CallClient') }}</th>
              <th style="width:90px">{{ $t('MCP.Panel.CallOutcome') }}</th>
              <th style="width:70px">{{ $t('MCP.Panel.CallPackets') }}</th>
              <th style="width:90px">{{ $t('MCP.Panel.CallCost') }}</th>
              <th style="width:80px"></th>
            </tr>
            </thead>
            <tbody>
            <tr v-if="calls.length === 0">
              <td colspan="9" class="mcp-empty">{{ $t('MCP.Panel.NoCalls') }}</td>
            </tr>
            <tr v-for="c in calls" :key="c.Id"
                class="mcp-call-row"
                :class="{ 'call-row-error': c.Outcome !== 'ok', 'call-row-selected': selectedCallId === c.Id }"
                :title="$t('MCP.Panel.RowClickHint')"
                @click="toggleCallDetail(c.Id)">
              <td @click.stop><input type="checkbox" :value="c.Id" v-model="callSelectedIds" /></td>
              <td>{{ c.CreateTime }}</td>
              <td>
                <code class="mcp-domain-name">{{ c.Tool }}</code>
                <div class="mcp-session-id">{{ c.Domain || '—' }}</div>
              </td>
              <!-- 名称列（2026-11-10）：工具的实际名称（工具页签元数据 Title），未匹配显示 — -->
              <td class="mcp-call-name-cell" :title="toolNameOf(c.Tool)">
                {{ toolNameOf(c.Tool) || '—' }}
              </td>
              <td>
                {{ c.Subject || '—' }}
                <div class="mcp-session-id">{{ c.Client || '—' }}<template v-if="c.SessionId"> · {{ c.SessionId }}</template></div>
              </td>
              <!-- 结论徽章（2026-11-10 配色修复）：原 bootstrap bg-* 类在本项目自绘主题下无样式 -->
              <td>
                <span class="mcp-outcome" :class="'mcp-outcome-' + (c.Outcome || 'error')">
                  {{ c.Outcome === 'ok' ? $t('MCP.Panel.CallOk') : (c.Outcome === 'denied' ? $t('MCP.Panel.CallDenied') : (c.Outcome === 'timeout' ? $t('MCP.Panel.CallTimeout') : $t('MCP.Panel.CallError'))) }}
                </span>
              </td>
              <td>
                <span v-if="c.HasPackets" class="mcp-outcome mcp-outcome-packets">{{ $t('MCP.Panel.CallHasPackets') }}</span>
                <span v-else class="mcp-session-id">—</span>
              </td>
              <td>{{ c.DurationMs }} ms</td>
              <td @click.stop>
                <button class="mcp-link-btn" @click="toggleCallDetail(c.Id)">
                  {{ selectedCallId === c.Id ? $t('MCP.Panel.Collapse') : $t('MCP.Panel.Detail') }}
                </button>
              </td>
            </tr>
            </tbody>
          </table>

          <!-- 分页（2026-11-08 常显：让用户知道支持翻页；每页条数可选） -->
          <div class="mcp-pager">
            <span class="mcp-pager-info">{{ $t('MCP.Panel.PageSizeLabel') }}</span>
            <select class="form-select form-select-sm mcp-page-size" :value="callPageSize"
                    @change="callPageSize = Number(($event.target as HTMLSelectElement).value); loadCalls(1)">
              <option :value="20">20</option>
              <option :value="50">50</option>
              <option :value="100">100</option>
            </select>
            <button class="btn btn-sm btn-outline-secondary" :disabled="callPage <= 1" @click="loadCalls(callPage - 1)">«</button>
            <span class="mcp-pager-info">{{ $t('MCP.Panel.PageInfo', { page: callPage, pages: callPages, total: callTotal }) }}</span>
            <button class="btn btn-sm btn-outline-secondary" :disabled="callPage >= callPages" @click="loadCalls(callPage + 1)">»</button>
          </div>
        </div>
      </div>

      <!-- ── 详情底部面板（2026-11-10）：请求/响应 双 Tab 高亮代码框 ── -->
      <template v-if="selectedCall">
        <div class="mcp-split-bar" :title="$t('MCP.Panel.SplitDragTip')" @mousedown.prevent="startCallsSplitDrag"></div>
        <div class="mcp-card mcp-call-detail-panel" :style="{ height: callDetailPaneH + 'px' }">
          <div class="mcp-card-header mcp-call-detail-head">
            <div class="mcp-call-tabs">
              <button class="mcp-call-tab" :class="{ active: callDetailTab === 'req' }" @click="callDetailTab = 'req'">
                {{ $t('MCP.Panel.CallTabReq') }}
              </button>
              <button class="mcp-call-tab" :class="{ active: callDetailTab === 'resp' }" @click="callDetailTab = 'resp'">
                {{ $t('MCP.Panel.CallTabResp') }}
              </button>
            </div>
            <div class="mcp-header-actions mcp-call-detail-meta">
              <span class="mcp-calllog-tip">{{ selectedCall.Tool }} · {{ selectedCall.DurationMs }} ms · {{ selectedCall.CreateTime }}</span>
              <button class="btn btn-sm btn-outline-primary mcp-mini-btn" @click="formatCallJson(true)">{{ $t('MCP.Panel.FormatJson') }}</button>
              <button class="btn btn-sm btn-outline-primary mcp-mini-btn" @click="formatCallJson(false)">{{ $t('MCP.Panel.MinifyJson') }}</button>
              <button class="btn btn-sm btn-outline-secondary mcp-mini-btn" @click="toggleCallDetail(selectedCall.Id)">{{ $t('common.close') }}</button>
            </div>
          </div>
          <div class="mcp-card-body mcp-call-detail-body">
            <!-- 请求 Tab：请求参数（详情全量） + 请求报文（报文类工具，懒加载） -->
            <div v-show="callDetailTab === 'req'" class="mcp-call-editor-stack">
              <div class="mcp-call-editor-block">
                <div class="mcp-call-detail-title">{{ $t('MCP.Panel.CallArgs') }}</div>
                <PacketEditor ref="callArgsEd" :auto-create="false" :edit-menu="false" :readonly="true"
                              :placeholder="$t('MCP.Panel.CallArgs')" class="mcp-call-editor" />
              </div>
              <div v-if="selectedCall.ReqPacket" class="mcp-call-editor-block">
                <div class="mcp-call-detail-title">{{ $t('MCP.Panel.CallReqPacket') }}</div>
                <PacketEditor ref="callReqPktEd" :auto-create="false" :edit-menu="false" :readonly="true"
                              :placeholder="$t('MCP.Panel.CallReqPacket')" class="mcp-call-editor" />
              </div>
              <div v-if="selectedCall.HasPackets && !selectedCall.ReqPacket && callDetailLoading.has(selectedCall.Id)"
                   class="mcp-call-detail-title">{{ $t('MCP.Panel.CallDetailLoading') }}</div>
            </div>
            <!-- 响应 Tab：返回结果（详情全量） + 响应报文（报文类工具，懒加载） -->
            <div v-show="callDetailTab === 'resp'" class="mcp-call-editor-stack">
              <div class="mcp-call-editor-block">
                <div class="mcp-call-detail-title">{{ $t('MCP.Panel.CallResult') }}</div>
                <PacketEditor ref="callResEd" :auto-create="false" :edit-menu="false" :readonly="true"
                              :placeholder="$t('MCP.Panel.CallResult')" class="mcp-call-editor" />
              </div>
              <div v-if="selectedCall.RespPacket" class="mcp-call-editor-block">
                <div class="mcp-call-detail-title">{{ $t('MCP.Panel.CallRespPacket') }}</div>
                <PacketEditor ref="callRespPktEd" :auto-create="false" :edit-menu="false" :readonly="true"
                              :placeholder="$t('MCP.Panel.CallRespPacket')" class="mcp-call-editor" />
              </div>
            </div>
          </div>
        </div>
      </template>
    </div>

    <!-- ══════════ Tab：接入 ══════════ -->
    <div v-show="tab === 'access'" class="mcp-tab-body">
      <div class="mcp-card">
        <div class="mcp-card-header">{{ $t('MCP.Panel.ConnectInfo') }}</div>
        <div class="mcp-card-body">
          <div class="mcp-kv">
            <span class="mcp-kv-label">{{ $t('MCP.Panel.Endpoint') }}</span>
            <span class="mcp-kv-value">
              <code class="mcp-endpoint">{{ endpointUrl }}</code>
              <button class="btn btn-sm btn-outline-primary mcp-mini-btn" @click="copyText(endpointUrl)">
                {{ $t('MCP.Panel.Copy') }}
              </button>
            </span>
          </div>

          <!-- 三步接入指引 -->
          <ol class="mcp-steps">
            <li>
              <b>{{ $t('MCP.Panel.StepKey') }}</b>
              <span>{{ $t('MCP.Panel.StepKeyDesc') }}</span>
            </li>
            <li>
              <b>{{ $t('MCP.Panel.StepClient') }}</b>
              <span>{{ $t('MCP.Panel.StepClientDesc') }}</span>
            </li>
            <li>
              <b>{{ $t('MCP.Panel.StepVerify') }}</b>
              <span>{{ $t('MCP.Panel.StepVerifyDesc') }}</span>
            </li>
          </ol>

          <div class="mcp-code-block" v-for="sample in accessSamples" :key="sample.title">
            <div class="mcp-code-title">
              {{ sample.title }}
              <button class="mcp-link-btn" @click="copyText(sample.code)">{{ $t('MCP.Panel.Copy') }}</button>
            </div>
            <pre class="mcp-code">{{ sample.code }}</pre>
          </div>

          <div class="mcp-note warn">
            <b>{{ $t('MCP.Panel.TroubleTitle') }}</b>
            <ul class="mcp-trouble">
              <li>{{ $t('MCP.Panel.Trouble-401') }}</li>
              <li>{{ $t('MCP.Panel.Trouble-Session') }}</li>
              <li>{{ $t('MCP.Panel.Trouble-Port') }}</li>
              <li>{{ $t('MCP.Panel.Trouble-Cert') }}</li>
            </ul>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
// McpConfigPanel.vue —— 「其他 > MCP接口」面板（3.407 全面重构）：
// 概览条 + 服务 / 工具 / 提示词 / 资源 / 会话 / 接入 六个页签。
//
// 与旧版的差异：
//   1. 状态语义修正：区分「配置已启用」「实例运行中」「重启中」，保存后轮询直到稳定，
//      不再出现「保存成功但状态卡在已停止」。
//   2. 工具页签：每项可展开查看描述 / 参数表（含类型、必填、说明）/ 原始 Schema；
//      支持关键字检索、按域一键启停。
//   3. 新增提示词页签：展示 prompts/list 的预置模板（给外部 AI 的接入说明书）。
//   4. 新增资源页签：展示 tss:// 静态资源与动态 URI 模板。
//   5. 禁用域改为勾选（旧版要求手打逗号串，打错静默失效）。
//   6. 接入页签补充三步指引与常见故障排查。
//
// 数据通道：TCP MainGui 指令 mcpManage（与 apiAuthManage 同款请求-回执模式）。
import { ref, reactive, computed, onMounted, onUnmounted, watch, nextTick } from 'vue';
// 可见性守卫（2026-10-08）：本面板用 v-show 常驻，会话页签的 5s 轮询在面板隐藏时应跳过
import { useVisibleGuard } from '@/composables/useVisibleGuard';
// 守卫工厂必须在 setup 同步期创建：本面板的定时器是在 watch(tab) 回调里建的，
// 而 watch 回调是 scheduler job，getCurrentInstance() 恒为 null（见 useVisibleGuard 文件头）
const guardVisible = useVisibleGuard();
import { useI18n } from 'vue-i18n';
import { $alert } from '@/components/js/utils/alert';
import tcpBus from '@/components/js/utils/tcpBus';
// 统一「ⓘ + 悬停气泡」提示组件（2026-10-09）：把原先散落各处的长文本小字提示
// （输入框下方一行说明、行内 hint）改为「标签后跟信息图标、悬停弹气泡」，
// 与设置页（ScanSetting / ApiAuthSetting）口径一致。
import HintIcon from '@/components/other/HintIcon.vue';
// 2026-11-10：详情底部面板的数据包高亮代码框（与其他报文框同一通用组件）+ JSON 格式化同口径实现
import PacketEditor from '@/components/common/PacketEditor.vue';
import { formatPacketJsonText } from '@/components/js/utils/packetJsonFormat';

const { t } = useI18n();

type TabKey = 'service' | 'tools' | 'prompts' | 'resources' | 'sessions' | 'calls' | 'access';
const tab = ref<TabKey>('service');

const status = ref<any>({
  Enabled: false, Running: false, Restarting: false,
  Sessions: 0, Tools: 0, Listen: ':8443', HttpListen: '', Domain: '', ApiEnabled: false, SseEnabled: true,
});
const sessions = ref<any[]>([]);
const tools = ref<any[]>([]);
const prompts = ref<any[]>([]);
const resources = ref<any[]>([]);
const saving = ref(false);
const savingTools = ref(false);
const refreshing = ref(false);
const toolFilter = ref('');
const expandedTools = ref(new Set<string>());

const form = ref<any>({
  Enabled: false,
  Path: '/mcp',
  ServerName: 'testsecscan-mcp',
  SessionTTL: 3600,
  MaxSessions: 64,
  CallTimeout: 15,
  RequireMcpPerm: true,
  AuditArgs: false,
  MaxItems: 500,
  SseEnabled: true,
  SseKeepAlive: 15,
});
const disabledDomains = ref(new Set<string>()); //被停用的工具域（改勾选式）
const toolsOffSet = ref(new Set<string>());     //被停用的工具名（工具粒度开关）

// ── TCP 请求-回执（apiAuthManage 同款：单 Action 单在途 + 10s 超时兜底）────────
const pending = new Map<string, { resolve: (v: any) => void; reject: (e: any) => void; timer: number }>();

function sendMcp(action: string, data: any = {}): Promise<any> {
  return new Promise((resolve, reject) => {
    const prev = pending.get(action);
    if (prev) {
      clearTimeout(prev.timer);
      prev.reject(new Error('timeout'));
    }
    const timer = window.setTimeout(() => {
      pending.delete(action);
      reject(new Error('timeout'));
    }, 10000);
    pending.set(action, { resolve, reject, timer });
    window.api?.TcpSend('MainGui', 'mcpManage', '', '', JSON.stringify({
      CommandA: 'mcpManage',
      Data: { Action: action, Data: data },
    }));
  });
}

// tcpBus 是 fan-out 广播（见 tcpBus.ts broadcast）：回调固定收到
// (c1, c2, c3, c4, source, data) 六个参数，须用 c2（二级指令）过滤本面板的回执；
// data 才是回执的原始 JSON（控制器 SendTcpDataJson 构帧的 {CommandA, Data} 字节）。
// 旧版只声明了第 1 个参数 raw 并把它当消息体解析——raw 实为一级指令字符串（"MainGui"），
// JSON.parse 恒失败静默 return，回执永远无人认领 ⇒ 所有请求走满 10s 超时
//（真机表现：面板数据空白、保存报「操作失败」，而控制器日志显示全部处理成功）。
function onTcpMessage(_c1: string, c2: string, _c3: string, _c4: string, _source: string, data: any) {
  // ── MITM 调试监听（2026-11-07）：实时流量 / 挂起包 / 控制回执（先于 mcpManage 过滤）──
  if (c2 === 'proxyHttpData' || c2 === 'proxyWebsocketData' || c2 === 'proxySSEData' || c2 === 'mitmInterceptData') {
    onMitmFrame(c2, data);
    return;
  }
  if (c2 === 'McpMitmControlResult') {
    resolveMitm(data);
    return;
  }
  if (c2 !== 'mcpManageResult') return;
  let msg: any = data;
  if (msg instanceof ArrayBuffer) {
    msg = new Uint8Array(msg);
  }
  if (typeof msg === 'string') {
    try { msg = JSON.parse(msg); } catch { return; }
  } else if (msg instanceof Uint8Array || Array.isArray(msg)) {
    try { msg = JSON.parse(new TextDecoder().decode(new Uint8Array(msg as ArrayLike<number>))); } catch { return; }
  }
  if (msg?.CommandA !== 'mcpManageResult') return;
  const payload = msg.Data;
  const action = payload?.Action ?? payload?.Data?.Action;
  const waiter = pending.get(action);
  if (!waiter) return;
  pending.delete(action);
  clearTimeout(waiter.timer);
  if (payload.OK) {
    //config.set 等动作没有 Data、只有 Message（如「MCP 配置已保存，HTTP 服务重启中」），
    //回传 Message 让保存提示展示控制器的具体文案；列表类动作 Data 恒有值（空表也是 []）
    waiter.resolve(payload.Data !== undefined ? payload.Data : payload.Message);
  } else {
    waiter.reject(new Error(payload.Message || 'error'));
  }
}

let unsubscribeTcp: (() => void) | null = null;

// ═══════════════════════════════════════════════════════════════════════════
// MITM 调试监听（2026-11-07）：McpMitmControl 统一通道（与 MCP mitm.* 工具同后端）
// 启动独立调试端口 → 实时流量 → 拦截挂起 → 修改请求/响应 → 放行/丢弃。
// 帧过滤：TaskIde 前缀 mcpmitm-（固定调试任务域，不与扫描任务混淆）。
// ═══════════════════════════════════════════════════════════════════════════
const MCP_MITM_PREFIX = 'mcpmitm-';
const mitmBusy = ref(false);
const mitmListening = ref(false);
const mitmSession = ref<any>({});
const mitmForm = reactive({ nodeUuid: '', mitmPort: '8891', controllerPort: '8899' });
const mitmTrafficRows = ref<any[]>([]);
const mitmPending = ref<any[]>([]);
const mitmInterceptOn = ref(false);
const mitmCapReq = ref(true);
const mitmCapResp = ref(false);
const mitmSel = ref<any>(null);
const mitmEditReq = ref('');
const mitmEditResp = ref('');
const mitmEditHost = ref('');
const mitmEditScheme = ref('');
const mitmTrafficCap = 500;

// sendMitm：单 Action 单在途 + 15s 超时（与 sendMcp 同款约定；McpMitmControlResult 回执
// 在 onTcpMessage → resolveMitm 认领，控制器按 Action 原样回显）
const mitmPendingCalls = new Map<string, { resolve: (v: any) => void; reject: (e: any) => void; timer: number }>();
function sendMitm(action: string, data: Record<string, unknown> = {}): Promise<any> {
  return new Promise((resolve, reject) => {
    const prev = mitmPendingCalls.get(action);
    if (prev) {
      clearTimeout(prev.timer);
      prev.reject(new Error('timeout'));
    }
    const timer = window.setTimeout(() => {
      mitmPendingCalls.delete(action);
      reject(new Error('timeout'));
    }, 15000);
    mitmPendingCalls.set(action, { resolve, reject, timer });
    window.api?.TcpSend('MainGui', 'McpMitmControl', '', '', JSON.stringify({
      CommandA: 'McpMitmControl',
      Data: { Action: action, ...data },
    }));
  });
}

// resolveMitm 认领 McpMitmControlResult（控制器 wasmGuiSend 的 {CommandA, Data:{Action, success, data|error}}）
function resolveMitm(data: any) {
  let msg: any = data;
  if (msg instanceof ArrayBuffer) msg = new Uint8Array(msg);
  if (typeof msg === 'string') {
    try { msg = JSON.parse(msg); } catch { return; }
  } else if (msg instanceof Uint8Array || Array.isArray(msg)) {
    try { msg = JSON.parse(new TextDecoder().decode(new Uint8Array(msg as ArrayLike<number>))); } catch { return; }
  }
  if (msg?.CommandA !== 'McpMitmControlResult') return;
  const payload = msg.Data || {};
  const action = String(payload.Action || '');
  const waiter = mitmPendingCalls.get(action);
  if (!waiter) return;
  mitmPendingCalls.delete(action);
  clearTimeout(waiter.timer);
  if (payload.success) waiter.resolve(payload.data !== undefined ? payload.data : payload);
  else waiter.reject(new Error(payload.error || 'error'));
}

// onMitmFrame 过滤 mcpmitm- 任务域的实时帧：流量入表、挂起包入队
function onMitmFrame(c2: string, data: any) {
  let msg: any = data;
  if (msg instanceof ArrayBuffer) msg = new Uint8Array(msg);
  if (typeof msg === 'string') {
    try { msg = JSON.parse(msg); } catch { return; }
  } else if (msg instanceof Uint8Array || Array.isArray(msg)) {
    try { msg = JSON.parse(new TextDecoder().decode(new Uint8Array(msg as ArrayLike<number>))); } catch { return; }
  }
  const d = msg?.Data ?? msg;
  const taskIde = String(d?.TaskIde || '');
  if (!taskIde.startsWith(MCP_MITM_PREFIX)) return;
  if (c2 === 'proxyHttpData') {
    // HttpCapturedFlow 摘要行（完整报文经 mitm.packet / mitm.traffic 的 IdeTraffic 取）
    mitmTrafficRows.value.unshift({
      IdeTraffic: d.IdeTraffic, Method: d.Method, Domain: d.Domain, URL: d.URL,
      StatusCode: d.StatusCode, RequestLength: d.RequestLength, ResponseLength: d.ResponseLength,
      RequestAt: d.RequestAt,
    });
    if (mitmTrafficRows.value.length > mitmTrafficCap) mitmTrafficRows.value.length = mitmTrafficCap;
    return;
  }
  if (c2 === 'mitmInterceptData') {
    // MitmInterceptPacket：挂起包（RawRequest/RawResponse 为 base64）
    const key = d.FlowId + '|' + d.Direction;
    const rows = mitmPending.value.filter((r) => (r.FlowId + '|' + r.Direction) !== key);
    rows.unshift(d);
    mitmPending.value = rows;
  }
}

async function mitmRefreshStatus(): Promise<void> {
  try {
    const st = await sendMitm('status');
    mitmListening.value = !!st?.Listening;
    mitmSession.value = st?.Session || {};
    if (mitmListening.value) {
      // 拉一次流量与挂起快照（实时帧只补增量，这里兜底刷新）
      const traffic = await sendMitm('traffic', { Limit: 200 });
      mitmTrafficRows.value = traffic?.Traffic || [];
      const pending = await sendMitm('pending');
      mitmPending.value = pending?.Pending || [];
    } else {
      mitmTrafficRows.value = [];
      mitmPending.value = [];
      mitmInterceptOn.value = false;
      mitmSel.value = null;
    }
  } catch { /* 控制器未连接时静默 */ }
}

async function mitmStart(): Promise<void> {
  if (mitmBusy.value) return;
  mitmBusy.value = true;
  try {
    await sendMitm('start', {
      NodeUUID: mitmForm.nodeUuid,
      MitmPort: mitmForm.mitmPort,
      ControllerPort: mitmForm.controllerPort,
    });
    // 节点两段确认需要几秒：延迟刷新状态
    setTimeout(() => { void mitmRefreshStatus(); }, 3000);
    setTimeout(() => { void mitmRefreshStatus(); }, 8000);
  } catch (e: any) {
    $alert.error(t('MCP.Mitm.Title'), e?.message === 'timeout' ? t('MCP.Mitm.Timeout') : (e?.message || t('common.failed')));
  } finally {
    mitmBusy.value = false;
  }
}

async function mitmStop(): Promise<void> {
  if (mitmBusy.value) return;
  mitmBusy.value = true;
  try {
    await sendMitm('stop');
  } catch { /* 停止失败下次再试 */ }
  mitmBusy.value = false;
  await mitmRefreshStatus();
}

async function mitmToggleIntercept(on: boolean): Promise<void> {
  try {
    await sendMitm('intercept', { Enable: on, Request: mitmCapReq.value, Response: mitmCapResp.value });
    mitmInterceptOn.value = on;
    if (!on) { mitmPending.value = []; mitmSel.value = null; }
  } catch (e: any) {
    $alert.error(t('MCP.Mitm.Title'), e?.message || t('common.failed'));
  }
}

// 捕获方向变化：拦截已开启时即时应用
async function mitmApplyCapture(): Promise<void> {
  if (!mitmInterceptOn.value) return;
  try { await sendMitm('intercept', { Enable: true, Request: mitmCapReq.value, Response: mitmCapResp.value }); } catch { /* 状态条静默 */ }
}

// b64 编解码（报文编辑）：UTF-8 优先，二进制回落 latin1（编辑语义可接受）
function mitmB64decode(s: string): string {
  try {
    const bin = atob(s || '');
    const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
    return new TextDecoder('utf-8', { fatal: false }).decode(bytes);
  } catch { try { return atob(s || ''); } catch { return ''; } }
}
function mitmB64encode(s: string): string {
  const bytes = new TextEncoder().encode(s);
  let bin = '';
  bytes.forEach((b) => { bin += String.fromCharCode(b); });
  return btoa(bin);
}

function mitmSelectPending(row: any): void {
  mitmSel.value = row;
  mitmEditReq.value = mitmB64decode(row.RawRequest || '');
  mitmEditResp.value = mitmB64decode(row.RawResponse || '');
  mitmEditHost.value = row.Host || '';
  mitmEditScheme.value = row.TLS === 'HTTPS' ? 'HTTPS' : (row.TLS === 'HTTP' ? 'HTTP' : '');
}

async function mitmForward(withEdits: boolean): Promise<void> {
  const row = mitmSel.value;
  if (!row) return;
  const data: Record<string, unknown> = { FlowId: row.FlowId, Direction: row.Direction };
  if (withEdits) {
    if (row.Direction === 'request') {
      data.RawRequest = mitmB64encode(mitmEditReq.value);
      if (mitmEditHost.value && mitmEditHost.value !== row.Host) data.NewHost = mitmEditHost.value;
      if (mitmEditScheme.value && mitmEditScheme.value !== row.TLS) data.NewScheme = mitmEditScheme.value;
    } else {
      data.RawResponse = mitmB64encode(mitmEditResp.value);
    }
  }
  try {
    await sendMitm('forward', data);
    mitmPending.value = mitmPending.value.filter((r) => !(r.FlowId === row.FlowId && r.Direction === row.Direction));
    mitmSel.value = null;
  } catch (e: any) {
    $alert.error(t('MCP.Mitm.Title'), e?.message || t('common.failed'));
  }
}

async function mitmDrop(): Promise<void> {
  const row = mitmSel.value;
  if (!row) return;
  try {
    await sendMitm('drop', { FlowId: row.FlowId, Direction: row.Direction });
    mitmPending.value = mitmPending.value.filter((r) => !(r.FlowId === row.FlowId && r.Direction === row.Direction));
    mitmSel.value = null;
  } catch (e: any) {
    $alert.error(t('MCP.Mitm.Title'), e?.message || t('common.failed'));
  }
}

function fmtMitmTime(ms: number): string {
  if (!ms) return '-';
  const d = new Date(ms);
  const p = (n: number) => String(n).padStart(2, '0');
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

// ── 派生展示 ────────────────────────────────────────────────────────────────

// 端点推导：与「设置>API 设置」同源——
//   3.425 起新控制器明文与 HTTPS **共用主端口**：HTTPEnabled=true →
//   http://<域名||127.0.0.1>:<API端口><path>（推荐，自签证书对部分 MCP 客户端不友好），
//   未启用 → https://<域名||127.0.0.1>:<API端口><path>。
//   旧控制器兼容：HTTPEnabled 为 undefined 时按旧语义（HttpListen 有值 = 独立明文端口
//   启用；HttpPlainOK===false 表示 bind 失败如被 Burp 占用 → 回落 HTTPS）。
const endpointUrl = computed(() => {
  const path = String(status.value.Path || form.value.Path || '/mcp');
  const host = String(status.value.Domain || '').replace(/^https?:\/\//, '').trim() || '127.0.0.1';
  const listen = String(status.value.Listen || ':8443');
  const apiPort = listen.startsWith(':') ? listen.slice(1) : listen.split(':').pop() || '8443';
  // 新控制器：同端口双协议，明文端点与 API 主端口一致
  if (status.value.HTTPEnabled === true) {
    return `http://${host}:${apiPort}${path}`;
  }
  // 旧控制器：独立明文端口（3.397 语义）
  const httpListen = String(status.value.HttpListen || '').trim();
  if (status.value.HTTPEnabled === undefined && httpListen && status.value.HttpPlainOK !== false) {
    const port = httpListen.startsWith(':') ? httpListen.slice(1) : httpListen.split(':').pop() || '8080';
    return `http://${host}:${port}${path}`;
  }
  return `https://${host}:${apiPort}${path}`;
});

// HTTP 明文监听启动失败原因（控制器 PlainListenState 上报；空 = 没有失败事实不告警）
const plainListenError = computed(() => {
  if (status.value.HttpPlainOK !== false) return '';
  return String(status.value.HttpPlainError || '').trim();
});

const apiEnabled = computed(() => status.value.ApiEnabled === true);
const totalToolCount = computed(() => tools.value.reduce((n, d) => n + (d.Count || 0), 0));
const enabledToolCount = computed(() => tools.value.reduce((n, d) => n + (d.EnabledCount || 0), 0));
const toolDomains = computed(() => tools.value.map((d) => d.Domain));
const latestProtocol = computed(() => (status.value.Protocols && status.value.Protocols[0]) || '2025-06-18');

// 健康度：三态（运行中 / 重启中 / 已停止）
const healthClass = computed(() => {
  if (status.value.Running) return 'ok';
  if (status.value.Restarting) return 'pending';
  return 'off';
});
const healthText = computed(() => {
  if (status.value.Running) return t('MCP.Panel.HealthRunning');
  if (status.value.Restarting) return t('MCP.Panel.HealthRestarting');
  return t('MCP.Panel.HealthStopped');
});
const healthSub = computed(() => {
  if (status.value.Running) return t('MCP.Panel.HealthRunningSub', { url: endpointUrl.value });
  if (status.value.Restarting) return t('MCP.Panel.HealthRestartingSub');
  return t('MCP.Panel.HealthStoppedSub');
});

const tabs = computed(() => [
  { key: 'service' as TabKey, label: 'MCP.Panel.TabService', badge: null as any },
  { key: 'tools' as TabKey, label: 'MCP.Panel.TabTools', badge: `${enabledToolCount.value}/${totalToolCount.value}` },
  { key: 'prompts' as TabKey, label: 'MCP.Panel.TabPrompts', badge: prompts.value.length ? String(prompts.value.length) : null },
  { key: 'resources' as TabKey, label: 'MCP.Panel.TabResources', badge: resources.value.length ? String(resources.value.length) : null },
  { key: 'sessions' as TabKey, label: 'MCP.Panel.TabSessions', badge: String(sessions.value.length) },
  { key: 'calls' as TabKey, label: 'MCP.Panel.TabCalls', badge: null as any },
  { key: 'access' as TabKey, label: 'MCP.Panel.TabAccess', badge: null as any },
]);

// ══════════ 历史调用（2026-11-07，用户需求：MCP 溯源）══════════
// 每行 = 一次 tools/call（控制器 handleToolsCall 落库 mcp_call_log）：
// 工具/域/会话/主体/参数/结果（截断快照）/结论（ok/error/timeout/denied）/耗时。
// 2026-11-08：被拒调用（denied）也落库；报文类工具（net.send/poc.test/mitm.packet/
// brute.start/stress.start）记录实际收发报文——列表只带 HasPackets 标记，点开详情
// 懒加载 calls.detail 拉完整行（含请求/响应报文），避免 20 行 × 64KB 拖慢列表回包。
const calls = ref<any[]>([]);
const callTotal = ref(0);
const callPage = ref(1);
const callPageSize = ref(20);          // 每页条数可选（20/50/100）
const callPages = computed(() => Math.max(1, Math.ceil(callTotal.value / callPageSize.value)));
const callFilter = ref('');
const callSelectedIds = ref<number[]>([]);
// 2026-11-10：详情由"行内展开"改为**底部面板**（请求/响应双 Tab 高亮代码框）——
// selectedCallId 记录当前查看的行（再次点击同一行关闭）；callDetailPaneH 为面板高度（拖分割条调整）。
const selectedCallId = ref<number | null>(null);
const callDetailPaneH = ref<number>(320);
const callDetailTab = ref<'req' | 'resp'>('req');
const callDetailLoading = ref(new Set<number>());   // calls.detail 在途（防重复拉取）
const callLogEnabled = ref(true);
const callLogDaysDraft = ref(30);
const allCallsSelected = computed(() => calls.value.length > 0 && callSelectedIds.value.length === calls.value.length);
const selectedCall = computed<any>(() => calls.value.find((c: any) => Number(c.Id) === Number(selectedCallId.value)) || null);

// 工具实际名称映射（2026-11-10「名称」列）：Name → Title（兜底 Description 前缀），来自工具页签元数据
const callToolNameMap = computed<Map<string, string>>(() => {
  const m = new Map<string, string>();
  for (const d of tools.value || []) {
    for (const x of d.Tools || []) {
      const title = String(x.Title || '').trim() || String(x.Description || '').trim().slice(0, 60);
      if (x.Name && title) m.set(String(x.Name), title);
    }
  }
  return m;
});
function toolNameOf(tool: string): string {
  return callToolNameMap.value.get(String(tool || '')) || '';
}

const loadCalls = async (page?: number) => {
  const target = page && page > 0 ? page : callPage.value;
  try {
    const data = await sendMcp('calls.list', {
      Keyword: callFilter.value,
      Page: target,
      PageSize: callPageSize.value,
    });
    calls.value = Array.isArray(data?.List) ? data.List : [];
    callTotal.value = Number(data?.Total || 0);
    callPage.value = Math.min(target, callPages.value);
    // 列表重载（翻页/搜索/删除/清空）后行集合已变：关闭底部详情面板，避免挂在旧行上
    selectedCallId.value = null;
    callSelectedIds.value = [];
  } catch (e: any) {
    $alert.error(t('MCP.Panel.TabCalls'), String(e?.message || e), 5000);
  }
};

// 详情懒加载（2026-11-08）：选中行时若还没拉过完整内容（含请求/响应报文），
// 发 calls.detail 按 Id 取全行 merge 进该行；失败不阻塞展示（参数/结果快照仍可看）。
// 2026-11-10：从"行内展开"改为底部面板——同一行再次点击关闭；换行时默认回到「请求」Tab。
const toggleCallDetail = async (id: number) => {
  if (selectedCallId.value === id) {
    selectedCallId.value = null;
    return;
  }
  selectedCallId.value = id;
  callDetailTab.value = 'req';
  const row = calls.value.find((c: any) => Number(c.Id) === Number(id));
  if (!row || row._detailLoaded || row._detailLoading) return;
  row._detailLoading = true;
  callDetailLoading.value = new Set(callDetailLoading.value).add(id);
  try {
    const data = await sendMcp('calls.detail', { Id: id });
    if (data) {
      row.ReqPacket = data.ReqPacket || '';
      row.RespPacket = data.RespPacket || '';
      row.ArgsJson = data.ArgsJson || row.ArgsJson;
      row.ResultText = data.ResultText || row.ResultText;
      row._detailLoaded = true;
    }
  } catch { /* 详情拉取失败保持快照展示，不打断 */ }
  finally {
    const loading = new Set(callDetailLoading.value);
    loading.delete(id);
    callDetailLoading.value = loading;
    row._detailLoading = false;
  }
};

// ── 详情底部面板：编辑器装载 / JSON 格式化与压缩 / 拖动调高（2026-11-10）──────────
const callArgsEd = ref<any>(null);
const callResEd = ref<any>(null);
const callReqPktEd = ref<any>(null);
const callRespPktEd = ref<any>(null);

/** 把当前选中行的 四段文本 装进对应编辑器（面板每次打开/换行/懒加载回包后调用） */
async function loadCallDetailTexts(): Promise<void> {
  await nextTick();
  const c = selectedCall.value;
  const args = c?.ArgsJson || '';
  const res = c?.ResultText || '';
  const reqPkt = c?.ReqPacket || '';
  const respPkt = c?.RespPacket || '';
  // 2026-11-12 修复：四个编辑器都是 auto-create=false，但此前从未调用 createEditor()——
  // useHttpEditor 对未创建的编辑器会**静默丢弃 setValue**，详情面板恒为空（用户只看到
  // placeholder 文案）。createEditor 幂等（组件内 created 标记），可安全重复调用；
  // 创建后 setValue 才生效，JSON 高亮由 useHttpEditor 的正文探测自动启用（与重放同款）。
  if (callArgsEd.value) {
    await callArgsEd.value.createEditor?.();
    await callArgsEd.value.whenReady?.();
    callArgsEd.value.setValue(args);
    callArgsEd.value.updateHeight?.();
  }
  if (callResEd.value) {
    await callResEd.value.createEditor?.();
    await callResEd.value.whenReady?.();
    callResEd.value.setValue(res);
    callResEd.value.updateHeight?.();
  }
  if (reqPkt && callReqPktEd.value) {
    await callReqPktEd.value.createEditor?.();
    await callReqPktEd.value.whenReady?.();
    callReqPktEd.value.setValue(reqPkt);
    callReqPktEd.value.updateHeight?.();
  } else if (callReqPktEd.value) {
    callReqPktEd.value.setValue('');
  }
  if (respPkt && callRespPktEd.value) {
    await callRespPktEd.value.createEditor?.();
    await callRespPktEd.value.whenReady?.();
    callRespPktEd.value.setValue(respPkt);
    callRespPktEd.value.updateHeight?.();
  } else if (callRespPktEd.value) {
    callRespPktEd.value.setValue('');
  }
}
watch([selectedCallId, () => selectedCall.value?.ArgsJson, () => selectedCall.value?.ResultText,
       () => selectedCall.value?.ReqPacket, () => selectedCall.value?.RespPacket],
  () => { void loadCallDetailTexts(); });
// 面板两个 Tab 用 v-show 常驻：在隐藏态创建/填充的 CodeMirror 尺寸可能不准，
// 切换 Tab 后 refresh 一次（轻量操作，不重建 DOM）
watch(callDetailTab, async () => {
  await nextTick();
  for (const ed of [callArgsEd.value, callResEd.value, callReqPktEd.value, callRespPktEd.value]) {
    ed?.refresh?.();
    ed?.updateHeight?.();
  }
});

/**
 * 请求参数/返回结果 的 JSON 格式化（pretty=true）与压缩（pretty=false）。
 * 只改显示快照（行对象），不回写数据库；非 JSON 内容弹提示不静默失败。
 * 报文（ReqPacket/RespPacket）带协议头，走 formatPacketJsonText 同口径（只处理 Body）。
 */
function formatCallJson(pretty: boolean): void {
  const c = selectedCall.value;
  if (!c) return;
  const isReq = callDetailTab.value === 'req';
  const primary: string = isReq ? String(c.ArgsJson || '') : String(c.ResultText || '');
  const target = isReq ? 'ArgsJson' : 'ResultText';
  try {
    const parsed = JSON.parse(primary);
    c[target] = JSON.stringify(parsed, null, pretty ? 2 : undefined) || '';
  } catch {
    // 可能是带协议头的报文形态（头 + 空行 + JSON Body）：走 header-preserving 的同口径
    const r = formatPacketJsonText(primary);
    if (r && ((pretty && r.formatted) || (!pretty && !r.formatted))) {
      c[target] = r.text;
    } else {
      $alert.warning(t('MCP.Panel.TabCalls'), t('MCP.Panel.NotJson'), 3000);
      return;
    }
  }
  void loadCallDetailTexts();
}

/** 列表与详情面板之间的分割条拖动：向上拖 → 详情变高（列表对应变矮，flex 自适应） */
function startCallsSplitDrag(e: MouseEvent): void {
  const startY = e.clientY;
  const startH = callDetailPaneH.value;
  const maxH = Math.max(160, Math.floor(window.innerHeight * 0.7));
  const onMove = (ev: MouseEvent) => {
    callDetailPaneH.value = Math.min(maxH, Math.max(120, startH + (startY - ev.clientY)));
    nextTick(() => { callArgsEd.value?.updateHeight?.(); callResEd.value?.updateHeight?.();
      callReqPktEd.value?.updateHeight?.(); callRespPktEd.value?.updateHeight?.(); });
  };
  const onUp = () => {
    document.removeEventListener('mousemove', onMove);
    document.removeEventListener('mouseup', onUp);
    document.body.style.cursor = '';
    document.body.style.userSelect = '';
  };
  document.body.style.cursor = 'row-resize';
  document.body.style.userSelect = 'none';
  document.addEventListener('mousemove', onMove);
  document.addEventListener('mouseup', onUp);
}

const toggleAllCalls = (checked: boolean) => {
  callSelectedIds.value = checked ? calls.value.map((c: any) => Number(c.Id)) : [];
};

const deleteSelectedCalls = async () => {
  if (callSelectedIds.value.length === 0) return;
  try {
    const data = await sendMcp('calls.delete', { Ids: callSelectedIds.value });
    $alert.success(t('MCP.Panel.TabCalls'), t('MCP.Panel.CallsDeleted', { n: Number(data?.Deleted || 0) }), 3000);
    await loadCalls();
  } catch (e: any) {
    $alert.error(t('MCP.Panel.TabCalls'), String(e?.message || e), 5000);
  }
};

const clearAllCalls = async () => {
  try {
    // 二次确认：清空不可恢复
    const ok = await $alert.confirm(t('MCP.Panel.ClearAllConfirm'));
    if (!ok) return;
    await sendMcp('calls.clear', {});
    $alert.success(t('MCP.Panel.TabCalls'), t('MCP.Panel.CallsCleared'), 3000);
    await loadCalls(1);
  } catch (e: any) {
    if (e?.message === 'cancelled') return;
    $alert.error(t('MCP.Panel.TabCalls'), String(e?.message || e), 5000);
  }
};

const loadCallLogConfig = async () => {
  try {
    const data = await sendMcp('calls.config.get', {});
    callLogEnabled.value = data?.CallLogEnabled !== false;
    callLogDaysDraft.value = Number(data?.CallLogDays ?? 30);
  } catch { /* 配置读取失败用默认值，不打断页面 */ }
};

const saveCallLogConfig = async (enabled: boolean, days: number) => {
  const safeDays = Math.max(0, Math.min(3650, Number(days) || 0));
  try {
    await sendMcp('calls.config.set', { CallLogEnabled: enabled, CallLogDays: safeDays });
    callLogEnabled.value = enabled;
    callLogDaysDraft.value = safeDays;
    $alert.success(t('MCP.Panel.TabCalls'), t('MCP.Panel.CallLogConfigSaved'), 2500);
  } catch (e: any) {
    $alert.error(t('MCP.Panel.TabCalls'), String(e?.message || e), 5000);
  }
};

// 工具检索过滤
const filteredDomains = computed(() => {
  const kw = toolFilter.value.toLowerCase().trim();
  if (!kw) return tools.value;
  return tools.value
      .map((d: any) => ({
        ...d,
        Tools: (d.Tools || []).filter((x: any) =>
            String(x.Name).toLowerCase().includes(kw) ||
            String(x.Title || '').toLowerCase().includes(kw) ||
            String(x.Description || '').toLowerCase().includes(kw)),
      }))
      .filter((d: any) => d.Tools.length > 0);
});

const promptSample = computed(() => JSON.stringify({
  jsonrpc: '2.0',
  id: 1,
  method: 'prompts/get',
  params: { name: prompts.value[0]?.Name || 'analyze-task', arguments: { taskId: '<taskId>' } },
}, null, 2));

const accessSamples = computed(() => [
  {
    title: t('MCP.Panel.SampleClaude'),
    code: JSON.stringify({
      mcpServers: {
        testsecscan: {
          url: endpointUrl.value,
          headers: { 'X-Api-Key': '<API Key>' },
        },
      },
    }, null, 2),
  },
  {
    title: t('MCP.Panel.SampleInit'),
    code: `curl -X POST ${endpointUrl.value} \\
  -H "Content-Type: application/json" \\
  -H "X-Api-Key: <API Key>" \\
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"${latestProtocol.value}","clientInfo":{"name":"curl","version":"1.0"}}}'

${t('MCP.Panel.SampleInitNote')}
curl -X POST ${endpointUrl.value} \\
  -H "Content-Type: application/json" \\
  -H "X-Api-Key: <API Key>" \\
  -H "Mcp-Session-Id: <session-id>" \\
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'`,
  },
]);

// ── 工具开关与详情 ──────────────────────────────────────────────────────────
function isToolEnabled(t0: any, d: any): boolean {
  if (d.Disabled) return false;
  return !toolsOffSet.value.has(t0.Name);
}

function toggleDomain(d: any, enabled: boolean) {
  const set = new Set(disabledDomains.value);
  if (enabled) set.delete(d.Domain); else set.add(d.Domain);
  disabledDomains.value = set;
  applyLocalDomainState();
}

// 依据「禁用域 + 停用工具」重算每域的 Disabled / EnabledCount / 每工具 Enabled
function applyLocalDomainState() {
  for (const dom of tools.value) {
    const domOff = disabledDomains.value.has(dom.Domain);
    dom.Disabled = domOff;
    let n = 0;
    for (const x of dom.Tools) {
      x.Enabled = !domOff && !toolsOffSet.value.has(x.Name);
      if (x.Enabled) n++;
    }
    dom.EnabledCount = n;
  }
}

function toggleTool(name: string, _d: any, enabled: boolean) {
  const set = new Set(toolsOffSet.value);
  if (enabled) set.delete(name); else set.add(name);
  toolsOffSet.value = set;
  applyLocalDomainState();
}

function toggleDetail(name: string) {
  const s = new Set(expandedTools.value);
  if (s.has(name)) s.delete(name); else s.add(name);
  expandedTools.value = s;
}

function permClass(code: string): string {
  if (code === 'mcp:admin') return 'danger';
  if (code === 'mcp:write') return 'warn';
  return 'safe';
}
function permLabel(code: string): string {
  if (code === 'mcp:admin') return t('MCP.Panel.PermAdmin');
  if (code === 'mcp:write') return t('MCP.Panel.PermWrite');
  return t('MCP.Panel.PermRead');
}

function prettySchema(t0: any): string {
  try {
    const s = typeof t0.Schema === 'string' ? JSON.parse(t0.Schema) : t0.Schema;
    return JSON.stringify(s, null, 2);
  } catch {
    return String(t0.Schema || '{}');
  }
}

// 从 JSON Schema 抽出参数行（properties + required）
function paramRows(t0: any): Array<{ name: string; type: string; required: boolean; desc: string; enum?: string[] }> {
  let schema: any = t0.Schema;
  try {
    if (typeof schema === 'string') schema = JSON.parse(schema);
  } catch { return []; }
  if (!schema || typeof schema !== 'object') return [];
  const props = schema.properties || {};
  const required: string[] = Array.isArray(schema.required) ? schema.required : [];
  return Object.keys(props).map((name) => {
    const p = props[name] || {};
    let type = p.type || '';
    if (!type && p.items) type = 'array';
    return {
      name,
      type: type || '-',
      required: required.includes(name),
      desc: p.description || '',
      enum: Array.isArray(p.enum) ? p.enum : undefined,
    };
  });
}

function virtualIdOf(sessionId: string): string {
  const id = String(sessionId || '');
  return 'MCP-' + (id.length > 8 ? id.slice(0, 8) : id);
}

// ── 动作 ────────────────────────────────────────────────────────────────────

async function refreshAll() {
  refreshing.value = true;
  try {
    const [st, cfg] = await Promise.all([sendMcp('status.get'), sendMcp('config.get')]);
    applyStatus(st);
    applyConfig(cfg);
  } catch (e: any) {
    if (e?.message !== 'timeout') $alert.error(t('MCP.Panel.LoadFail'));
  } finally {
    refreshing.value = false;
  }
}

function applyStatus(st: any) {
  if (!st) return;
  const merged = { ...status.value, ...st };
  // 若后端未给 Restarting（旧版），按「配置已开但实例未起」自行推导
  if (st.Restarting === undefined && st.Running === undefined && typeof st.Enabled === 'boolean') {
    merged.Running = !!st.Enabled;
    merged.Restarting = false;
  }
  status.value = merged;
}

function applyConfig(cfg: any) {
  if (!cfg) return;
  form.value = { ...form.value, ...cfg };
  disabledDomains.value = new Set(cfg.ToolsetsOff || []);
  toolsOffSet.value = new Set(cfg.ToolsOff || []);
}

async function switchTab(key: TabKey) {
  tab.value = key;
  if (key === 'tools') {
    await loadTools();
    void mitmRefreshStatus();
  }
  else if (key === 'prompts') await loadPrompts();
  else if (key === 'resources') await loadResources();
  else if (key === 'sessions') await loadSessions();
  else if (key === 'access') await loadEndpoint();
}

async function loadTools() {
  try {
    tools.value = (await sendMcp('tools.list')) || [];
    applyLocalDomainState();
  } catch (e: any) {
    if (e?.message !== 'timeout') $alert.error(t('MCP.Panel.LoadFail'));
  }
}

async function loadPrompts() {
  try {
    prompts.value = (await sendMcp('prompts.list')) || [];
  } catch (e: any) {
    if (e?.message !== 'timeout') $alert.error(t('MCP.Panel.LoadFail'));
  }
}

async function loadResources() {
  try {
    resources.value = (await sendMcp('resources.list')) || [];
  } catch (e: any) {
    if (e?.message !== 'timeout') $alert.error(t('MCP.Panel.LoadFail'));
  }
}

async function loadEndpoint() {
  try {
    const ep = await sendMcp('endpoint.get');
    if (ep) status.value = { ...status.value, ...ep, Protocol: ep.Protocols?.[0] };
  } catch {
    /* 端点信息失败不影响主流程 */
  }
}

async function loadSessions() {
  try {
    sessions.value = (await sendMcp('session.list')) || [];
  } catch (e: any) {
    if (e?.message !== 'timeout') $alert.error(t('MCP.Panel.LoadFail'));
  }
}

function buildConfigPayload() {
  return {
    ...form.value,
    ToolsetsOff: [...disabledDomains.value],
    ToolsOff: [...toolsOffSet.value],
  };
}

/**
 * waitForServiceStable 保存后轮询状态直到稳定：
 * 后端 restartHttpsServer 是异步的（StopHttps 最多等 30s + 重建），旧版只等 3s 单次
 * 刷新会读到重启中间态并固化「已停止」。这里在期望「启用」时持续轮询，直到
 * Running=true；期望「关闭」时轮询到 Running=false；最长约 20s。
 */
async function waitForServiceStable(expectEnabled: boolean, maxMs = 20000): Promise<void> {
  const deadline = Date.now() + maxMs;
  const interval = 1200;
  while (Date.now() < deadline) {
    await new Promise((r) => window.setTimeout(r, interval));
    try {
      const st = await sendMcp('status.get');
      applyStatus(st);
      if (expectEnabled && st?.Running) return;
      if (!expectEnabled && !st?.Running) return;
    } catch {
      // 重启窗口内 TCP 管理通道可能短暂无响应，继续重试
    }
  }
}

async function saveConfig() {
  saving.value = true;
  try {
    const msg = await sendMcp('config.set', buildConfigPayload());
    $alert.success(msg || t('MCP.Panel.Saved'));
    applyStatus({ Enabled: form.value.Enabled, Restarting: form.value.Enabled });
    await waitForServiceStable(!!form.value.Enabled);
    await refreshAll();
  } catch (e: any) {
    $alert.error(e?.message === 'timeout' ? t('MCP.Panel.LoadFail') : String(e?.message || e));
  } finally {
    saving.value = false;
  }
}

async function saveTools() {
  savingTools.value = true;
  try {
    const msg = await sendMcp('config.set', buildConfigPayload());
    $alert.success(msg || t('MCP.Panel.Saved'));
    await waitForServiceStable(!!form.value.Enabled);
    await refreshAll();
    await loadTools();
  } catch (e: any) {
    $alert.error(e?.message === 'timeout' ? t('MCP.Panel.LoadFail') : String(e?.message || e));
  } finally {
    savingTools.value = false;
  }
}

async function kickSession(id: string) {
  const ok = await $alert.confirm(t('MCP.Panel.KickConfirm'));
  if (!ok) return;
  try {
    await sendMcp('session.kick', { Id: id });
    $alert.success(t('MCP.Panel.KickOk'));
    sessions.value = (await sendMcp('session.list')) || [];
  } catch (e: any) {
    $alert.error(e?.message === 'timeout' ? t('MCP.Panel.LoadFail') : t('MCP.Panel.KickFail'));
  }
}

async function copyPromptCall(p: any) {
  const args: any = {};
  for (const a of p.Args || []) {
    args[a.Name] = a.Required ? `<${a.Name}>` : '';
  }
  const req = {
    jsonrpc: '2.0',
    id: 1,
    method: 'prompts/get',
    params: { name: p.Name, arguments: args },
  };
  await copyText(JSON.stringify(req, null, 2));
}

async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text);
    $alert.success(t('MCP.Panel.Copied'));
  } catch {
    $alert.error(t('MCP.Panel.LoadFail'));
  }
}

onMounted(() => {
  unsubscribeTcp = tcpBus.on('*', onTcpMessage);
  // 首屏：状态 + 配置 + 工具 + 提示词 + 资源（页签徽章需要计数）
  Promise.all([refreshAll(), loadTools(), loadPrompts(), loadResources()]).catch(() => {});
});

// ── 会话页签自动轮询（2026-10-01）──
// 「调用次数」只在 tools/call 受理时累加（initialize/tools/list 不算），旧版会话列表
// 仅在切页签/手动刷新时拉取 ⇒ 用户看到"连接着但调用次数一直 0"：既可能是客户端
// 确实没调过工具，也可能只是列表没刷新。页签激活期间每 5 秒自动刷新一次，
// 面板不可见（用户切到其它侧边栏页，v-show display:none）时跳过拉取。
let sessionPollTimer: ReturnType<typeof setInterval> | null = null;
function stopSessionPoll(): void {
  if (sessionPollTimer) { clearInterval(sessionPollTimer); sessionPollTimer = null; }
}
watch(tab, (t) => {
  stopSessionPoll();
  if (t === 'sessions') {
    void loadSessions();
    // 可见性守卫（2026-10-08 统一到共用件）：面板被 v-show 隐藏（display:none）时跳过拉取。
    // 原先这里是内联的 document.querySelector('.mcp-panel') + offsetParent 判定，现改用
    // useVisibleGuard —— 判定口径一致（同一 offsetParent 惯例），但不再依赖全局选择器
    // （全局查询在多实例/重挂载时会取到别的节点，且每次 tick 都要遍历 DOM）。
    sessionPollTimer = setInterval(guardVisible(() => { void loadSessions(); }), 5000);
    return;
  }
  // 历史调用页签：切换时拉列表 + 配置（记录开关/保留天数）
  if (t === 'calls') {
    void loadCalls(1);
    void loadCallLogConfig();
  }
});
onUnmounted(() => {
  unsubscribeTcp?.();
  stopSessionPoll();
  pending.forEach((p) => clearTimeout(p.timer));
  pending.clear();
});
</script>

<style scoped>
/* 全部显式浅色值，与 .app-content-panel（白底）/ .settings-card 的全局观感一致；
   不使用不存在的主题变量（上一版深色回落的根因）。 */
/* ⚠️ 滚动权说明：App.vue 的 `.app-content-panel > *`（scoped 后特异性同为 0-2-0 且
   样式注入顺序更晚）会以 overflow:hidden 覆盖同特异性选择器的 overflow-y:auto ——
   此前面板整体被无声裁掉（工具 62 条/接入页无法滚动、看着像被底部状态条挡住的根因）。
   现面板本体采用 flex 列布局且自身不滚（overflow:hidden 与全局规则同向），
   滚动发生在 .mcp-tab-body —— 它不是 .app-content-panel 的直接子元素，不受该规则影响。 */
.mcp-panel,
.app-content-panel > .mcp-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
  box-sizing: border-box;
  color: var(--tss-fg, #212529);
  font-size: 13px;
}

/* ── 概览条 ─────────────────────────────────────────────────────────── */
.mcp-hero {
  flex: none; /* 概览条常驻不被压缩（滚动发生在 .mcp-tab-body） */
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  border: 1px solid var(--tss-border, var(--tss-border, #e3e6ea));
  border-radius: 6px;
  margin-bottom: 10px;
  background: var(--tss-hover, #f8f9fa);
}
.mcp-hero.ok { background: #eef8f1; border-color: #bfe3cb; }
.mcp-hero.pending { background: #fff8e6; border-color: #f0dcae; }
.mcp-hero.off { background: var(--tss-hover, #f8f9fa); border-color: var(--tss-border, #e3e6ea); }

.mcp-hero-main { display: flex; align-items: center; gap: 10px; }
.mcp-hero-dot {
  width: 9px; height: 9px; border-radius: 50%; flex: none;
  background: #adb5bd;
}
.mcp-hero.ok .mcp-hero-dot { background: #198754; box-shadow: 0 0 0 3px rgba(25,135,84,.15); }
.mcp-hero.pending .mcp-hero-dot { background: #e0a800; box-shadow: 0 0 0 3px rgba(224,168,0,.15); animation: mcp-pulse 1.2s ease-in-out infinite; }
.mcp-hero.off .mcp-hero-dot { background: #adb5bd; }
@keyframes mcp-pulse { 0%,100% { opacity: 1; } 50% { opacity: .35; } }

.mcp-hero-title { font-weight: 600; font-size: 13px; }
.mcp-hero.ok .mcp-hero-title { color: #146c43; }
.mcp-hero.pending .mcp-hero-title { color: #8a6100; }
.mcp-hero-sub { font-size: 12px; color: var(--tss-fg-dim, #6c757d); margin-top: 2px; word-break: break-all; }
.mcp-hero-actions { display: flex; gap: 8px; flex: none; }

/* ── 页签（2026-10-09：改为与其他功能一致的按钮式页签）─────────────────────
   与 ScanLog.vue 的 `.nav.nav-tabs` + `.btn` 口径一致：未选中 = btn-outline-primary，
   选中 = btn-primary；外观由全局 ui-base.css 的 .btn 变体提供，此处仅做排布与间距微调。 */
.mcp-tabs {
  flex: none; /* 页签栏常驻不被压缩（滚动发生在 .mcp-tab-body） */
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 0 0 8px;
  margin: 0;
  list-style: none;
  border-bottom: 1px solid var(--tss-border, var(--tss-border, #e3e6ea));
}
.mcp-tabs .nav-item { margin-bottom: 0; }
.mcp-tabs .btn { font-size: 13px; padding: .3rem .75rem; }
.mcp-tab-badge {
  display: inline-block;
  margin-left: 6px;
  padding: 0 7px;
  border-radius: 9px;
  background: rgba(255, 255, 255, .28);
  color: inherit;
  font-size: 11px;
  line-height: 17px;
}
.mcp-tabs .btn-outline-primary .mcp-tab-badge { background: var(--tss-code-bg, #e9ecef); }

/* 概览条 + 页签常驻可见（面板本体不滚），滚动下放到每个页签内容区：
   各页签独立滚动、切换页签保留各自的滚动位置；v-show 的五个 tab-body 中
   只有可见者参与 flex 布局，flex:1 + min-height:0 + overflow-y:auto 即可。
   子元素必须 flex:none 保持自然高度 —— 否则 .mcp-card 会被 flex-shrink 压缩、
   自身的 overflow:hidden 把长列表（如 62 个工具）裁掉，内容区反而不可滚 */
.mcp-tab-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 12px 4px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.mcp-tab-body > * { flex: none; }

/* ── 卡片 ───────────────────────────────────────────────────────────── */
.mcp-card {
  width: 100%;
  border: 1px solid var(--tss-border, var(--tss-border, #e3e6ea));
  border-radius: 6px;
  background: var(--tss-card, #fff);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.06);
  overflow: hidden;
}
.mcp-card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 14px;
  font-weight: 600;
  font-size: 13px;
  border-bottom: 1px solid var(--tss-border, var(--tss-border, #e3e6ea));
  background: var(--tss-hover, #f8f9fa);
}
.mcp-header-actions { display: flex; gap: 8px; align-items: center; }
/* 刷新 / 保存工具开关（2026-11-07 用户要求）：更宽、不换行，显示不下省略号截断 */
.mcp-header-actions .btn {
  min-width: 132px;
  max-width: 200px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.mcp-card-body { display: flex; flex-direction: column; gap: 12px; padding: 12px 14px; }

/* ── 状态与键值 ─────────────────────────────────────────────────────── */
.mcp-state { font-size: 12px; padding: 2px 10px; border-radius: 10px; }
.mcp-state.on { color: #198754; border: 1px solid #198754; background: #eaf6ef; }
.mcp-state.off { color: #b02a37; border: 1px solid #b02a37; background: #fdf0f0; }

.mcp-kv-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(340px, 1fr)); gap: 8px 20px; }
.mcp-kv { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; }
.mcp-kv-label { min-width: 96px; color: var(--tss-fg-dim, #495057); flex: none; }
.mcp-kv-value { display: inline-flex; align-items: center; gap: 6px; flex-wrap: wrap; }

.mcp-endpoint {
  font-size: 12px;
  padding: 3px 8px;
  border-radius: 4px;
  background: var(--tss-hover, #f8f9fa);
  border: 1px solid var(--tss-border, var(--tss-border, #e3e6ea));
  color: var(--tss-primary, #0d6efd);
  word-break: break-all;
}
.mcp-chip {
  font-size: 12px;
  padding: 2px 7px;
  border-radius: 4px;
  background: var(--tss-code-bg, #f1f3f5);
  color: var(--tss-fg, #212529);
}
.mcp-mini-btn { padding: 1px 7px; font-size: 12px; }

/* ── 统计卡 ─────────────────────────────────────────────────────────── */
.mcp-stat-row { display: flex; gap: 10px; flex-wrap: wrap; }
.mcp-stat {
  flex: 1 1 110px;
  border: 1px solid var(--tss-border, var(--tss-border, #e9ecef));
  border-radius: 6px;
  padding: 8px 12px;
  background: var(--tss-hover, #fbfcfd);
}
.mcp-stat-num { font-size: 19px; font-weight: 600; color: var(--tss-primary, #0d6efd); line-height: 1.2; }
.mcp-stat-label { font-size: 12px; color: var(--tss-fg-dim, #6c757d); margin-top: 2px; }

/* ── 表单 ───────────────────────────────────────────────────────────── */
.mcp-form-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 10px 16px; }
.mcp-field { display: flex; flex-direction: column; gap: 3px; margin: 0; }
.mcp-field-label { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; color: var(--tss-fg-dim, #495057); }

.mcp-switch-list { display: flex; flex-wrap: wrap; gap: 8px 26px; }
.mcp-switch-item { display: inline-flex; align-items: center; gap: 4px; }
.mcp-switch-label { display: inline-flex; align-items: center; gap: 8px; margin-bottom: 0; }
.mcp-save-bar { display: flex; align-items: center; gap: 8px; }
.mcp-card-header > span { display: inline-flex; align-items: center; gap: 4px; }

.mcp-row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }

/* ── 提示 / 说明 ────────────────────────────────────────────────────── */
.mcp-hint { font-size: 12px; color: var(--tss-fg-dim, #6c757d); }
.mcp-hint-inline { font-size: 12px; color: var(--tss-fg-dim, #adb5bd); }
.mcp-note {
  font-size: 12px; color: var(--tss-fg-dim, #495057); line-height: 1.7;
  padding: 8px 12px; border-radius: 4px; border: 1px solid var(--tss-border, var(--tss-border, #e3e6ea)); background: var(--tss-hover, #f8f9fa);
}
.mcp-note.ok { background: #eef8f1; border-color: #bfe3cb; }
.mcp-note.warn { background: #fff8e6; border-color: #f0dcae; }
.mcp-note-detail { display: block; margin-top: 4px; color: var(--tss-fg-dim, #6c757d); }

.mcp-trouble { margin: 6px 0 0; padding-left: 18px; }
.mcp-trouble li { margin-bottom: 3px; }

/* ── 工具 ───────────────────────────────────────────────────────────── */
.mcp-search { max-width: 220px; }
.mcp-domain { border: 1px solid var(--tss-border, var(--tss-border, #e9ecef)); border-radius: 6px; padding: 8px 10px; }
.mcp-domain + .mcp-domain { margin-top: 10px; }
.mcp-domain-header {
  display: flex; align-items: center; gap: 10px;
  padding-bottom: 6px; border-bottom: 1px dashed var(--tss-border, var(--tss-border, #e9ecef)); margin-bottom: 6px;
}
.mcp-domain-name { color: var(--tss-primary, #0d6efd); background: transparent; font-weight: 600; }
.mcp-domain-count { color: var(--tss-fg-dim, #6c757d); font-size: 12px; }
.mcp-domain-spacer { flex: 1; }

.mcp-tool-list { display: flex; flex-direction: column; gap: 2px; }
.mcp-tool-item { padding: 4px 6px; border-radius: 4px; }
.mcp-tool-item:hover { background: var(--tss-hover, #fafbfc); }
.mcp-tool-item.off { opacity: .55; }
.mcp-tool-head { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
/* 工具描述常显（2026-10-01）：不再折叠进详情——用户要求不展开也能看到每个工具的用途 */
.mcp-tool-desc { color: var(--tss-fg-dim, #868e96); font-size: 12px; line-height: 1.5; margin: 2px 0 0 38px; overflow: hidden; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; }
.mcp-tool-spacer { flex: 1; }
.mcp-tool-name { color: var(--tss-fg, #212529); background: transparent; }
.mcp-tool-title { color: var(--tss-fg-dim, #6c757d); font-size: 12px; }

.mcp-tool-detail {
  margin: 6px 0 4px 26px; padding: 10px 12px;
  background: var(--tss-hover, #fbfcfd); border: 1px solid var(--tss-border, var(--tss-border, #eef1f4)); border-radius: 5px;
}
.mcp-detail-desc { color: var(--tss-fg, #343a40); line-height: 1.7; margin-bottom: 8px; }
.mcp-detail-sec { margin-top: 8px; }
.mcp-detail-label { display: block; font-size: 12px; color: var(--tss-fg-dim, #6c757d); margin-bottom: 4px; font-weight: 600; }

.mcp-param-table { margin-bottom: 0; font-size: 12px; }
.mcp-param-table th { color: var(--tss-fg-dim, #6c757d); font-weight: 600; font-size: 12px; border-top: none; }
.mcp-param-type { color: var(--tss-primary, #0d6efd); font-family: monospace; font-size: 11px; }
.mcp-param-desc { color: var(--tss-fg-dim, #495057); }
.mcp-param-enum { color: var(--tss-fg-dim, #6c757d); }

/* ── 标签 ───────────────────────────────────────────────────────────── */
.mcp-tag {
  display: inline-block; font-size: 11px; padding: 1px 7px; border-radius: 9px;
  border: 1px solid var(--tss-border, var(--tss-border, #e3e6ea)); background: var(--tss-hover, #f8f9fa); color: var(--tss-fg-dim, #495057); white-space: nowrap;
}
.mcp-tag.safe { color: #198754; border-color: #bfe3cb; background: #eef8f1; }
.mcp-tag.warn { color: #8a6100; border-color: #f0dcae; background: #fff8e6; }
.mcp-tag.danger { color: #b02a37; border-color: #f0c2c7; background: #fdf0f0; }
.mcp-tag.plain { color: var(--tss-fg-dim, #6c757d); }

.mcp-link-btn {
  border: none; background: none; color: var(--tss-primary, #0d6efd); font-size: 12px;
  cursor: pointer; padding: 0 4px; white-space: nowrap;
}
.mcp-link-btn:hover { text-decoration: underline; }

/* ── 提示词 ─────────────────────────────────────────────────────────── */
.mcp-prompt-item { border: 1px solid var(--tss-border, var(--tss-border, #e9ecef)); border-radius: 6px; padding: 10px 12px; }
.mcp-prompt-item + .mcp-prompt-item { margin-top: 10px; }
.mcp-prompt-head { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.mcp-prompt-name { color: var(--tss-primary, #0d6efd); background: transparent; font-weight: 600; }
.mcp-prompt-desc { color: var(--tss-fg-dim, #495057); flex: 1; min-width: 200px; }
.mcp-prompt-args { margin-top: 8px; }
.mcp-arg-chips { display: flex; flex-wrap: wrap; gap: 8px; }
.mcp-arg-chip {
  display: inline-flex; align-items: center; gap: 6px;
  font-size: 12px; padding: 3px 10px; border-radius: 12px;
  border: 1px solid var(--tss-border, var(--tss-border, #e3e6ea)); background: var(--tss-hover, #f8f9fa);
}
.mcp-arg-chip.required { border-color: #f0c2c7; background: #fdf0f0; }
.mcp-arg-desc { color: var(--tss-fg-dim, #6c757d); }
.mcp-arg-star { color: #b02a37; font-weight: 700; }

/* ── 资源 / 表格 ────────────────────────────────────────────────────── */
.mcp-table { margin-bottom: 0; }
.mcp-uri { color: var(--tss-primary, #0d6efd); background: transparent; font-size: 12px; }

/* ── 代码块 ─────────────────────────────────────────────────────────── */
.mcp-code-block { display: flex; flex-direction: column; gap: 4px; }
.mcp-code-title { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--tss-fg-dim, #495057); font-weight: 600; }
.mcp-code {
  margin: 0; padding: 10px; font-size: 12px; border-radius: 4px;
  background: var(--tss-hover, #f8f9fa); border: 1px solid var(--tss-border, var(--tss-border, #e3e6ea)); color: var(--tss-fg, #212529);
  white-space: pre-wrap; word-break: break-all; max-height: 260px; overflow: auto;
}
.mcp-code-sm { max-height: 180px; font-size: 11px; }

/* ── 接入步骤 ───────────────────────────────────────────────────────── */
.mcp-steps { margin: 0; padding-left: 20px; }
.mcp-steps li { margin-bottom: 6px; line-height: 1.7; }
.mcp-steps li b { color: var(--tss-primary, #0d6efd); margin-right: 6px; }
.mcp-steps li span { color: var(--tss-fg-dim, #495057); }

/* ── 空态与加载 ─────────────────────────────────────────────────────── */
.mcp-empty { text-align: center; color: var(--tss-fg-dim, #6c757d); padding: 14px 0; }
.mcp-spinner {
  display: inline-block; width: 12px; height: 12px;
  border: 2px solid rgba(255, 255, 255, 0.4); border-top-color: #fff;
  border-radius: 50%; vertical-align: -2px; margin-right: 6px;
  animation: mcp-spin 0.8s linear infinite;
}
.mcp-spinner.dark { border-color: rgba(0,0,0,.2); border-top-color: var(--tss-fg-dim, #495057); }
@keyframes mcp-spin { to { transform: rotate(360deg); } }

/* ── MITM 调试监听卡片（2026-11-07）───────────────────────────────────── */
.mcp-mitm-card { border-color: var(--tss-primary, #0d6efd); }
.mcp-mitm-body { gap: 8px; }
.mcp-mitm-port { width: 96px; }
.mcp-mitm-btn.start {
  color: #198754; border: 1px solid #198754; background: transparent;
}
.mcp-mitm-btn.start:hover:not(:disabled) { background: #198754; color: #fff; }
.mcp-mitm-btn.stop {
  color: #fff; border: 1px solid #dc3545; background: #dc3545; min-width: 132px;
}
.mcp-mitm-btn.stop:hover:not(:disabled) { background: #bb2d3b; border-color: #bb2d3b; }
.mcp-mitm-btn { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.mcp-mitm-status { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; font-size: 12px; }
.mcp-mitm-kv { color: var(--tss-fg-dim, #495057); }
.mcp-mitm-kv code { color: var(--tss-fg, #212529); }
.mcp-mitm-hint { color: var(--tss-fg-dim, #6c757d); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; flex: 1 1 200px; }
.mcp-mitm-intercept-row { display: flex; align-items: center; gap: 18px; flex-wrap: wrap; padding: 6px 0; border-top: 1px solid var(--tss-border, #e9ecef); border-bottom: 1px solid var(--tss-border, #e9ecef); }
.mcp-mitm-intercept-row .mcp-switch-label { display: inline-flex; align-items: center; gap: 6px; margin: 0; font-size: 12.5px; }
.mcp-mitm-sec-title { font-size: 12.5px; font-weight: 600; color: var(--tss-fg-dim, #495057); margin-top: 2px; }
.mcp-mitm-pend-row {
  display: flex; align-items: center; gap: 8px; padding: 5px 10px; font-size: 12.5px;
  border: 1px solid var(--tss-border, #e9ecef); border-radius: 8px; cursor: pointer; min-width: 0;
}
.mcp-mitm-pend-row:hover { background: var(--tss-hover, #f8f9fa); }
.mcp-mitm-pend-row.sel { border-color: var(--tss-primary, #0d6efd); background: var(--tss-hover, #f1f6ff); }
.mcp-mitm-method { color: var(--tss-primary, #0d6efd); flex-shrink: 0; }
.mcp-mitm-url { flex: 1 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mcp-mitm-code { color: var(--tss-fg-dim, #6c757d); flex-shrink: 0; }
.mcp-mitm-edit { display: flex; flex-direction: column; gap: 8px; padding: 8px 10px; border: 1px solid var(--tss-primary, #0d6efd); border-radius: 8px; }
.mcp-mitm-edit-row { display: flex; flex-direction: column; gap: 4px; }
.mcp-mitm-edit-label { font-size: 12px; color: var(--tss-fg-dim, #495057); }
.mcp-mitm-editor {
  width: 100%; box-sizing: border-box; font-family: Consolas, Menlo, Monaco, monospace;
  font-size: 12px; line-height: 1.5; padding: 8px 10px; border: 1px solid var(--tss-border, #dee2e6);
  border-radius: 8px; background: var(--tss-code-bg, #f8f9fa); color: var(--tss-fg, #212529);
  resize: vertical; overflow: auto;
}
.mcp-mitm-editor:focus { outline: none; border-color: var(--tss-primary, #0d6efd); }
.mcp-mitm-override { display: flex; gap: 8px; flex-wrap: wrap; }
.mcp-mitm-override .form-control { width: 240px; max-width: 100%; }
.mcp-mitm-actions { display: flex; gap: 8px; flex-wrap: wrap; }
.mcp-mitm-table-wrap { max-height: 320px; overflow: auto; border: 1px solid var(--tss-border, #e9ecef); border-radius: 8px; }
.mcp-mitm-table { margin: 0; font-size: 12px; }
.mcp-mitm-table th { position: sticky; top: 0; background: var(--tss-card, #fff); z-index: 1; }
.mcp-mitm-table td { white-space: nowrap; }
.mcp-mitm-time { color: var(--tss-fg-dim, #6c757d); }
.mcp-tag.off { color: var(--tss-fg-dim, #6c757d); border: 1px solid var(--tss-border, #dee2e6); background: transparent; }
.mcp-tag.resp { color: #b02a37; border: 1px solid #b02a37; background: #fdf0f0; }
/* ── 历史调用页签（2026-11-07）────────────────────────────── */
.mcp-calllog-config { display: flex; align-items: center; gap: 18px; flex-wrap: wrap; margin-bottom: 10px; }
.mcp-calllog-days { display: inline-flex; align-items: center; gap: 6px; font-size: 13px; }
.mcp-days-input { width: 84px; }
.mcp-calllog-tip { color: var(--tss-fg-dim, #6c757d); font-size: 12px; }
.call-row-error td { background: rgba(220, 53, 69, 0.05); }
/* 行左键直开详情（2026-11-12）：行可点 + 悬停提示 */
.mcp-call-row { cursor: pointer; }
.mcp-call-row:hover td { background: rgba(74, 128, 240, 0.05); }
.mcp-call-row.call-row-selected td { background: rgba(74, 128, 240, 0.09); }
.mcp-call-detail td { background: var(--tss-code-bg, #f8f9fa); }
.mcp-call-detail-block { margin-bottom: 8px; }
.mcp-call-detail-block:last-child { margin-bottom: 0; }
.mcp-call-detail-title { font-size: 12px; font-weight: 600; color: var(--tss-fg-dim, #475569); margin-bottom: 4px; }
.mcp-call-pre {
  margin: 0; padding: 8px 10px; max-height: 260px; overflow: auto;
  border-radius: 6px; background: var(--tss-card, #fff); border: 1px solid var(--tss-border, #e9ecef);
  font-family: 'JetBrains Mono', monospace; font-size: 12px; line-height: 1.6;
  white-space: pre-wrap; word-break: break-all; color: var(--tss-fg, #212529);
}
.mcp-pager { display: flex; align-items: center; justify-content: center; gap: 10px; margin-top: 10px; }
.mcp-pager-info { font-size: 12px; color: var(--tss-fg-dim, #6c757d); }
/* 每页条数选择（2026-11-08 分页常显配套） */
.mcp-page-size { width: auto; padding: 2px 6px; font-size: 12px; }

/* ── 历史调用改版（2026-11-10）：结论徽章配色 / 名称列 / 底部详情面板 ────────── */

/* 结论徽章：固定配色（此前用 bootstrap 的语义徽章类，在本项目自绘主题下无样式——
   徽章只剩圆角壳，文字与背景同色看不清；2026-11-10 用户报障根因） */
.mcp-outcome {
  display: inline-block;
  padding: 2px 10px;
  border-radius: 11px;
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.5;
  white-space: nowrap;
}
.mcp-outcome-ok      { background: #eaf6ef; color: #15803d; border: 1px solid #b7ebc4; }
.mcp-outcome-denied  { background: #f1f5f9; color: #475569; border: 1px solid #cbd5e1; }
.mcp-outcome-timeout { background: #fffbeb; color: #b45309; border: 1px solid #fde68a; }
.mcp-outcome-error   { background: #fef2f2; color: #b91c1c; border: 1px solid #fecaca; }
.mcp-outcome-packets { background: #eef6ff; color: #1d4ed8; border: 1px solid #bfdbfe; }

/* 选中行高亮（底部详情面板展示的是这一行） */
.call-row-selected td { background: rgba(74, 128, 240, 0.08); }
.mcp-call-name-cell { max-width: 260px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

/* 列表 / 详情 上下分栏：列表占剩余高度、内部滚动；详情面板定高（分割条拖动调整） */
.mcp-calls-body { overflow: hidden; }
.mcp-calls-body > .mcp-calls-list-card { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; }
.mcp-calls-list-card .mcp-card-body { flex: 1; min-height: 0; overflow-y: auto; }

/* 分割条（拖动调整详情面板高度） */
.mcp-split-bar {
  flex: none;
  height: 6px;
  border-radius: 3px;
  cursor: row-resize;
  background: var(--tss-border, #e3e6ea);
  transition: background-color 0.15s ease;
}
.mcp-split-bar:hover, .mcp-split-bar:active { background: var(--tss-primary, #4a80f0); }

/* 详情面板：头部 Tab + 操作按钮；正文为编辑器栈 */
.mcp-call-detail-panel { flex: none; display: flex; flex-direction: column; overflow: hidden; }
.mcp-call-detail-panel .mcp-card-header { padding: 6px 12px; }
.mcp-call-detail-meta .btn { min-width: 0; max-width: none; }
.mcp-call-detail-meta .mcp-calllog-tip { max-width: 340px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mcp-call-tabs { display: flex; gap: 6px; }
.mcp-call-tab {
  padding: 4px 18px;
  border: 1px solid var(--tss-border, #dee2e6);
  border-radius: 5px;
  background: transparent;
  color: var(--tss-fg, #334155);
  font-size: 12.5px;
  cursor: pointer;
  white-space: nowrap;
}
.mcp-call-tab:hover { border-color: var(--tss-primary, #4a80f0); color: var(--tss-primary, #4a80f0); }
.mcp-call-tab.active { background: var(--tss-primary, #4a80f0); border-color: var(--tss-primary, #4a80f0); color: #fff; }
.mcp-call-detail-panel .mcp-card-body { flex: 1; min-height: 0; overflow: hidden; padding: 8px 12px; display: flex; }
.mcp-call-editor-stack { display: flex; flex-direction: column; gap: 8px; flex: 1; min-width: 0; min-height: 0; }
.mcp-call-editor-block { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 4px; }
.mcp-call-editor { flex: 1; min-height: 0; position: relative; }
.mcp-call-editor :deep(.tss-packet-editor) { height: 100%; }
</style>
