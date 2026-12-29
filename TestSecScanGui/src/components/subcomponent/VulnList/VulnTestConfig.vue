<!-- VulnTestConfig.vue — 测试验证（yaml / go 共用）
     请求包/返回包 标签 + 分屏对比 + 分割条 + CodeMirror 高亮 + Hex 视图
     运行结果位于右侧面板/独立 Tab 切换 -->
<template>
  <div class="vuln-list-test-content">
    <div class="vuln-list-config-group vuln-list-config-group-fill">
      <!-- 头部 -->
      <div class="vuln-list-group-header">
        <svg class="vuln-list-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14.5 10c-.83 0-1.5-.67-1.5-1.5v-5c0-.83.67-1.5 1.5-1.5s1.5.67 1.5 1.5v5c0 .83-.67 1.5-1.5 1.5z"/><path d="M20.5 10H19V8.5c0-.83.67-1.5 1.5-1.5s1.5.67 1.5 1.5-.67 1.5-1.5 1.5z"/><path d="M9.5 14c.83 0 1.5.67 1.5 1.5v5c0 .83-.67 1.5-1.5 1.5S8 21.33 8 20.5v-5c0-.83.67-1.5 1.5-1.5z"/><path d="M3.5 14H5v1.5c0 .83-.67 1.5-1.5 1.5S2 16.33 2 15.5 2.67 14 3.5 14z"/><path d="M14 14.5c0-.83.67-1.5 1.5-1.5h5c.83 0 1.5.67 1.5 1.5s-.67 1.5-1.5 1.5h-5c-.83 0-1.5-.67-1.5-1.5z"/><path d="M15.5 19H14v1.5c0 .83.67 1.5 1.5 1.5s1.5-.67 1.5-1.5-.67-1.5-1.5-1.5z"/><path d="M10 9.5C10 8.67 9.33 8 8.5 8h-5C2.67 8 2 8.67 2 9.5S2.67 11 3.5 11h5c.83 0 1.5-.67 1.5-1.5z"/><path d="M8.5 5H10V3.5C10 2.67 9.33 2 8.5 2S7 2.67 7 3.5 7.67 5 8.5 5z"/></svg>
        <h4 class="vuln-list-group-title">{{ $t('VulnList.Tab.TestVerify') }}</h4>
        <!-- 正在验证的漏洞标识（实时）：漏洞名称 + [漏洞唯一标识 VulnIde] + 当前选定的验证模板类型。
             名称/标识随左侧列表选中（或被编辑）的那一篇实时变化；末尾的类型胶囊随上面「验证类型」下拉实时变化。 -->
        <div class="vtc-verifying" :class="{ 'is-empty': !verifyingVulnName && !verifyingVulnIde }">
          <span class="vtc-verifying-dot" aria-hidden="true"></span>
          <span class="vtc-verifying-label">{{ $t('VulnTest.Label.Verifying') }}</span>
          <template v-if="verifyingVulnName || verifyingVulnIde">
            <span class="vtc-verifying-name" :title="verifyingVulnName || verifyingVulnIde">{{ verifyingVulnName || $t('VulnTest.Label.UnnamedVuln') }}</span>
            <span class="vtc-verifying-ide">[{{ verifyingVulnIde || $t('VulnTest.Label.NoIde') }}]</span>
            <span class="vtc-verifying-type">{{ verifyTypeLabel }}</span>
          </template>
          <span v-else class="vtc-verifying-none">{{ $t('VulnTest.Empty.NoVulnSelected') }}</span>
        </div>
      </div>

      <!-- 工具栏 -->
      <div class="vuln-list-test-toolbar" v-if="props.VulnConf.TestConfig">
        <div class="vuln-list-test-controls">
          <div class="vuln-list-test-ctrl-item">
            <label class="vuln-list-test-ctrl-label">{{ $t('VulnTest.Field.VerifyType') }}</label>
            <select v-model="vulnType" class="vuln-list-test-select">
              <option value="yaml">{{ $t('VulnTest.Template.Yaml') }}</option>
              <option value="go">{{ $t('VulnTest.Template.Go') }}</option>
              <option value="wasm">{{ $t('VulnTest.Template.Wasm') }}</option>
            </select>
          </div>
          <!-- 请求包：按 POC 请求数量显示 第 N 个请求包 -->
          <div class="vuln-list-test-ctrl-item">
            <label class="vuln-list-test-ctrl-label">{{ $t('VulnDetail.Label.RequestPacket') }}</label>
            <select v-model="selectedRequestIndex" class="vuln-list-test-select">
              <option v-for="opt in requestOptions" :key="opt.index" :value="opt.index">{{ opt.label }}</option>
            </select>
          </div>
          <div class="vuln-list-test-ctrl-item">
            <label class="vuln-list-test-ctrl-label">{{ $t('VulnTest.Field.Engine') }}</label>
            <select v-model="props.VulnConf.TestConfig.EngineNode" class="vuln-list-test-select" @focus="loadEngines" @click="loadEngines">
              <option v-if="!onlineNodes.length" value="">{{ $t('VulnTest.Empty.NoOnlineNode') }}</option>
              <option v-for="n in onlineNodes" :key="n.NodeUUID" :value="n.NodeUUID">
                {{ n.NodeName || n.NodeUUID }}
              </option>
            </select>
          </div>
          <div class="vuln-list-test-ctrl-item vuln-list-test-https">
            <span class="vuln-list-test-ctrl-label">{{ $t('VulnTest.Field.ForceHttps') }}</span>
            <div class="vuln-list-toggle-container">
              <input type="checkbox" id="forceHttps" v-model="props.VulnConf.TestConfig.ForceHttps" class="vuln-list-toggle-input">
              <label for="forceHttps" class="vuln-list-toggle-label"><span class="vuln-list-toggle-slider"></span></label>
              <span class="vuln-list-toggle-text">{{ props.VulnConf.TestConfig.ForceHttps ? $t('common.on') : $t('common.off') }}</span>
            </div>
          </div>
          <!-- 请求主机胶囊（2026-11-10，用户需求：运行测试按钮前加一个"自动获取请求的主机地址"标签，双击可直接编辑）：
               自动识别自请求包的 Host 头；双击进入编辑，回车/失焦提交（同步改写请求包里的 Host 头）。 -->
          <div class="vuln-list-test-ctrl-item vtc-host-item">
            <label class="vuln-list-test-ctrl-label">{{ $t('VulnTest.Label.HostAuto') }}</label>
            <div class="vtc-host-pill" :class="{ 'is-empty': !targetHost }" :title="$t('VulnTest.Tip.HostAuto')" @dblclick="startHostEdit">
              <template v-if="!hostEditing">{{ targetHost || $t('VulnTest.Host.Unset') }}</template>
              <input v-else ref="hostInputEl" v-model="hostDraft" class="vtc-host-input"
                     :placeholder="$t('VulnTest.Host.Unset')"
                     @keydown.enter.prevent="commitHostEdit"
                     @keydown.esc.prevent="cancelHostEdit"
                     @blur="commitHostEdit"
                     @click.stop>
            </div>
          </div>
          <button @click="runTest" class="vuln-list-btn vuln-list-btn-success">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="5 3 19 12 5 21 5 3"/></svg>
            {{ $t('VulnTest.Action.RunTest') }}
          </button>
          <button @click="clearTest" class="vuln-list-btn vuln-list-btn-warning">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>
            {{ $t('common.clear') }}
          </button>
        </div>
      </div>

      <!-- 主体：顶部 Tab 导航 + 垂直自适应内容区 -->
      <div class="vuln-list-test-body">
        <nav class="vuln-pkt-nav">
          <div class="vuln-pkt-tabs">
            <template v-if="!isSplitView">
              <button class="vuln-pkt-tab" :class="{ active: activeTab === 'request' }" @click="setActiveTab('request')">{{ $t('VulnDetail.Label.RequestPacket') }}</button>
              <button class="vuln-pkt-tab" :class="{ active: activeTab === 'response' }" @click="setActiveTab('response')">{{ $t('common.responsePacket') }}</button>
              <button class="vuln-pkt-tab" :class="{ active: activeTab === 'RunResult' }" @click="setActiveTab('RunResult')">{{ $t('VulnTest.Field.RunResult') }}</button>
              <template v-if="activeTab === 'request'">
                <button class="vuln-pkt-tab vuln-pkt-tab-sm" :class="{ active: reqMode === 'hex' }" @click="toggleReqHex" :title="$t('common.toggleHex')">Hex</button>
                <!-- 载入示例（紧邻 Hex 右侧）：每点击一次在 POST 示例报文间轮询切换 -->
                <button class="vuln-pkt-tab vuln-pkt-tab-sm" @click="loadSample" :title="$t('VulnTest.Action.LoadSampleTip')">{{ $t('VulnTest.Action.LoadSample') }}</button>
                <!-- 上一个包/下一个包（2026-11-10，用户需求）：POC 多组请求包一次全跑完后，
                     在"原始包 + 各实际发送包"之间逐个查看请求/响应渲染结果；第一个包是原始包。 -->
                <template v-if="navItems.length > 1">
                  <span class="vtc-pkt-nav-label">{{ navLabel }}</span>
                  <button class="vuln-pkt-tab vuln-pkt-tab-sm" :disabled="navIndex <= 0" @click="navPrev" :title="$t('VulnTest.Action.PrevPacket')">‹</button>
                  <button class="vuln-pkt-tab vuln-pkt-tab-sm" :disabled="navIndex >= navItems.length - 1" @click="navNext" :title="$t('VulnTest.Action.NextPacket')">›</button>
                  <span v-if="currentIsOriginal" class="vtc-pkt-nav-tag">{{ $t('VulnTest.Label.OriginalPacket') }}</span>
                </template>
              </template>
              <template v-else-if="activeTab === 'response'">
                <button class="vuln-pkt-tab vuln-pkt-tab-sm" :class="{ active: resMode === 'hex' }" @click="toggleResHex" :title="$t('common.toggleHex')">Hex</button>
                <!-- 渲染（2026-11-10，用户需求）：Hex 后方加渲染，把当前返回包的响应体交给 iframe 渲染预览 -->
                <button class="vuln-pkt-tab vuln-pkt-tab-sm" :class="{ active: resMode === 'render' }" @click="toggleResRender" :title="$t('Replay.Title.RenderPreview')">{{ $t('common.render') }}</button>
              </template>
            </template>
            <template v-else>
              <span class="vuln-pkt-label">{{ $t('VulnDetail.Label.RequestPacket') }}</span>
              <button class="vuln-pkt-tab vuln-pkt-tab-sm" :class="{ active: reqMode === 'hex' }" @click="toggleReqHex" :title="$t('common.requestHex')">Hex</button>
              <button class="vuln-pkt-tab vuln-pkt-tab-sm" @click="loadSample" :title="$t('VulnTest.Action.LoadSampleTip')">{{ $t('VulnTest.Action.LoadSample') }}</button>
              <template v-if="navItems.length > 1">
                <span class="vtc-pkt-nav-label">{{ navLabel }}</span>
                <button class="vuln-pkt-tab vuln-pkt-tab-sm" :disabled="navIndex <= 0" @click="navPrev" :title="$t('VulnTest.Action.PrevPacket')">‹</button>
                <button class="vuln-pkt-tab vuln-pkt-tab-sm" :disabled="navIndex >= navItems.length - 1" @click="navNext" :title="$t('VulnTest.Action.NextPacket')">›</button>
                <span v-if="currentIsOriginal" class="vtc-pkt-nav-tag">{{ $t('VulnTest.Label.OriginalPacket') }}</span>
              </template>
              <span style="flex:1"></span>
              <span class="vuln-pkt-label">{{ $t('common.responsePacket') }}</span>
              <button class="vuln-pkt-tab vuln-pkt-tab-sm" :class="{ active: resMode === 'hex' }" @click="toggleResHex" :title="$t('common.responseHex')">Hex</button>
              <button class="vuln-pkt-tab vuln-pkt-tab-sm" :class="{ active: resMode === 'render' }" @click="toggleResRender" :title="$t('Replay.Title.RenderPreview')">{{ $t('common.render') }}</button>
            </template>
            <!-- 分屏切换按钮（始终在最右） -->
            <button class="vuln-pkt-tab" :class="{ active: isSplitView }" style="margin-left:auto" :title="$t('common.splitCompare')" @click="toggleSplitView">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="2" y="3" width="9" height="18" rx="1"/><rect x="13" y="3" width="9" height="18" rx="1"/>
              </svg>
            </button>
          </div>
        </nav>

        <!-- 内容区域：根据当前选中的 Tab 切换显示编辑器或运行结果 -->
        <!-- 数据包编辑区 (当为请求包/返回包标签或开启分屏时显示) -->
        <div v-show="isSplitView || activeTab !== 'RunResult'" class="vuln-pkt-editor" :class="isSplitView ? 'vuln-pkt-editor-split' : 'vuln-pkt-editor-single'">
          <div class="vuln-pkt-pane" :class="{ 'pane-hidden': !isSplitView && activeTab !== 'request' }" :style="isSplitView ? { flex: leftPaneFlex } : {}">
            <div class="vuln-pkt-wrapper" @contextmenu.prevent.stop="openPktCtxMenu($event, 'req')">
              <PacketLoadingBar :loading="reqLoading" />
              <div class="vtc-pkt-editor-area">
                <PacketEditor
                  ref="reqEditorComp"
                  :auto-create="false"
                  :edit-menu="false"
                  placeholder="POST /login HTTP/1.1&#10;Host: example.com&#10;&#10;{...}"
                  @bytes-change="onReqBytesChange"
                />
                <HexEditor v-if="reqMode === 'hex'" :rawBytes="reqBytes" style="height:100%;position:absolute;inset:0;" />
              </div>
              <!-- 数据包状态栏（2026-11-10，用户需求）：请求方法/URL + 请求包长度 -->
              <div class="vtc-pkt-statusbar">
                <span v-if="curNavMeta.url" class="vtc-st vtc-st-url" :title="curNavMeta.url">{{ curNavMeta.method }} {{ curNavMeta.url }}</span>
                <span class="vtc-st">{{ $t('VulnTest.Status.ReqLen') }}: {{ reqLenText }}</span>
              </div>
            </div>
          </div>
          <div v-show="isSplitView" class="vuln-pkt-divider" @mousedown.prevent="startHorizontalDrag"></div>
          <div class="vuln-pkt-pane" :class="{ 'pane-hidden': !isSplitView && activeTab !== 'response' }" :style="isSplitView ? { flex: rightPaneFlex } : {}">
            <div class="vuln-pkt-wrapper" @contextmenu.prevent.stop="openPktCtxMenu($event, 'resp')">
              <PacketLoadingBar :loading="resLoading" />
              <div class="vtc-pkt-editor-area">
                <PacketEditor
                  ref="resEditorComp"
                  :auto-create="false"
                  :edit-menu="false"
                  :readonly="true"
                  :placeholder="$t('common.Ph.responsePacket')"
                  @bytes-change="onResBytesChange"
                />
                <HexEditor v-if="resMode === 'hex'" :rawBytes="resBytes" style="height:100%;position:absolute;inset:0;" />
                <!-- 渲染预览（2026-11-10）：sandbox 全关，纯静态渲染；响应体来自当前查看的包 -->
                <iframe v-if="resMode === 'render'" class="vtc-render-frame" :srcdoc="resRenderHtml" sandbox=""></iframe>
              </div>
              <!-- 数据包状态栏（2026-11-10，用户需求）：返回包状态码/返回包长度/请求用时 -->
              <div class="vtc-pkt-statusbar">
                <span class="vtc-st vtc-st-code" :class="respStatusCls">{{ $t('VulnTest.Status.StatusCode') }}: {{ respStatusCode }}</span>
                <span class="vtc-st">{{ $t('VulnTest.Status.RespLen') }}: {{ respLenText }}</span>
                <span class="vtc-st">{{ $t('VulnTest.Status.TimeCost') }}: {{ respTimeText }}</span>
                <span v-if="currentIsOriginal && judgeExchange" class="vtc-st vtc-st-judge" :title="judgeExchangeTip">{{ $t('VulnTest.Status.JudgePacket') }}</span>
              </div>
            </div>
          </div>
        </div>

        <!-- 报文右键菜单（3.538 发送到重放/爆破；3.567 补 撤销·剪切·复制·粘贴·全选，与快捷键同源）
             ★ 容器必须 `@mousedown.prevent`：否则点菜单会先让 CodeMirror 失焦、选区消失，
               「剪切 / 复制」就作用不到用户刚选的内容（不报错、只"点了没反应"）。 -->
        <div v-if="pktCtx.show" ref="pktCtxMenuEl" v-ctx-fit class="vtc-ctx" :style="{ top: pktCtx.y + 'px', left: pktCtx.x + 'px' }" @mousedown.prevent @click.stop>
          <template v-for="it in pktEditItems" :key="'ed-' + it.key">
            <div v-if="it.dividerBefore" class="vtc-ctx-sep"></div>
            <div class="vtc-ctx-item" :class="{ muted: it.disabled }" @click="pickEditItem(it)">
              {{ it.label }}<span v-if="it.keys" class="vtc-ctx-key">{{ it.keys }}</span>
            </div>
          </template>
          <div class="vtc-ctx-sep"></div>
          <!-- 格式化 JSON / 还原（2026-11-07，用户需求：所有高亮数据包框右键统一提供） -->
          <div class="vtc-ctx-item" @click="pktCtxFormatJson">{{ $t('common.formatJson') }}</div>
          <div class="vtc-ctx-sep"></div>
          <div class="vtc-ctx-item" @click="pktCtxSendReplay">{{ $t('common.sendToReplay') }}</div>
          <div class="vtc-ctx-item" @click="pktCtxSendBrute">{{ $t('common.sendToBrute') }}</div>
          <div class="vtc-ctx-sep"></div>
          <div class="vtc-ctx-item muted" @click="pktCtx.show = false">{{ $t('common.cancel') }}</div>
        </div>

        <!-- 运行结果区 (仅当选中运行结果 Tab 且未分屏时显示)
             2026-11-10 胶囊化（用户需求：运行结果显示的内容太简陋）：
             ① 摘要胶囊行（运行结果/是否命中/HTTP 请求数/总用时/命中 Payload）；
             ② 错误横幅（此前"运行失败"悬停看不到原因——现在状态胶囊与横幅都会给出 Error）；
             ③ 匹配规则判定：每条规则 匹配类型/部位/条件/期望值/实际值 + 命中胶囊（数据来自节点回传 MatchEvidence，
                与「漏洞配置>匹配结果」的判断条件一一对应）；
             ④ 漏洞发现胶囊 + POC 日志。 -->
        <div v-show="!isSplitView && activeTab === 'RunResult'" class="vuln-list-run-result">
          <div class="vuln-list-run-result-head">
            <span class="vuln-list-run-result-title">{{ $t('VulnTest.Field.RunResult') }}</span>
            <span class="vuln-list-run-result-status" :class="'run-status-' + runState" :title="lastRun?.Error || ''">{{ runStatusText }}</span>
          </div>
          <div class="vuln-list-run-result-body">
            <!-- 摘要胶囊行 -->
            <div v-if="runSummary.length" class="vtc-run-caps">
              <span v-for="c in runSummary" :key="c.label" class="vtc-run-cap" :class="c.cls">{{ c.label }}: {{ c.value }}</span>
            </div>
            <!-- 错误横幅 -->
            <div v-if="lastRun?.Error" class="vtc-run-error">
              <span class="vtc-run-error-icon">✕</span>
              <span class="vtc-run-error-text">{{ lastRun.Error }}</span>
            </div>
            <!-- 匹配规则判定（逐条） -->
            <template v-if="matchEvidence.length">
              <div class="vtc-run-section">{{ $t('VulnTest.Field.MatchRules') }}</div>
              <div v-for="ev in matchEvidence" :key="ev.Index" class="vtc-run-rule">
                <div class="vtc-run-rule-head">
                  <span class="vtc-run-chip vtc-run-chip-idx">#{{ ev.Index }}</span>
                  <span v-if="ev.Logic" class="vtc-run-chip vtc-run-chip-logic">{{ ev.Logic.toUpperCase() }}</span>
                  <span class="vtc-run-chip">{{ ev.MatchType }}</span>
                  <span class="vtc-run-chip">{{ ev.Target || 'body' }}</span>
                  <span class="vtc-run-chip">{{ ev.Condition }}</span>
                  <span class="vtc-run-hit" :class="ev.Hit ? 'is-ok' : 'is-no'">{{ ev.Hit ? '✓ ' + $t('VulnTest.Status.RuleHit') : '✗ ' + $t('VulnTest.Status.RuleMiss') }}</span>
                </div>
                <div class="vtc-run-compare">
                  <div class="vtc-run-compare-row">
                    <span class="vtc-run-k">{{ $t('VulnTest.Status.Expected') }}</span>
                    <span class="vtc-run-v">{{ ev.Content || '—' }}</span>
                  </div>
                  <div class="vtc-run-compare-row">
                    <span class="vtc-run-k">{{ $t('VulnTest.Status.Actual') }}</span>
                    <span class="vtc-run-v" :class="{ 'is-hit': ev.Hit }">{{ ev.Evidence || '—' }}</span>
                  </div>
                </div>
              </div>
            </template>
            <!-- 漏洞发现 -->
            <template v-if="runFindings.length">
              <div class="vtc-run-section">{{ $t('VulnTest.Status.FindingCount', { count: runFindings.length }) }}</div>
              <div v-for="(f, i) in runFindings" :key="'f-' + i" class="vtc-run-rule">
                <div class="vtc-run-rule-head">
                  <span class="vtc-run-chip">{{ f.Level || '—' }}</span>
                  <span class="vtc-run-cap vtc-run-cap-found">{{ f.Name }}</span>
                </div>
                <div class="vtc-run-compare">
                  <div class="vtc-run-compare-row"><span class="vtc-run-v">{{ f.Detail || f.Evidence || f.URL || '' }}</span></div>
                </div>
              </div>
            </template>
            <!-- POC 日志 -->
            <div v-for="(line, i) in runResultLines" :key="'l-' + i" class="vuln-list-run-line">{{ line }}</div>
            <div v-if="!hasRunOutput" class="vuln-list-run-empty">{{ $t('VulnTest.Empty.RunToSeeLogs') }}</div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { eventBus } from '@/components/js/utils/eventBus'
import { sendPacketToBrute, textToBase64, parseMethodFromRequest } from '@/components/js/utils/bruteSend'
import { $alert } from '@/components/js/utils/alert'
import { latin1ToBytes } from '@/components/js/useHttpEditor'
// 通用报文编辑框组件：内部统一 useHttpEditor + HlightHttpEditor.css，
// 与「数据包重放」同款视口虚拟化 / 高亮 / 字体（2026-10-21）
import PacketEditor from '@/components/common/PacketEditor.vue'
import HexEditor from '@/components/js/HexEditor.vue'
import PacketLoadingBar from '@/components/common/PacketLoadingBar.vue'
import { usePacketSideLoading } from '@/components/js/utils/packetLoading'
// 「载入示例」的 POST 报文样例（复用爆破列表样例子集；纯函数模块，有单测钉住轮询行为）
import { nextVulnTestSample } from '@/components/js/utils/vulnTest/vulnTestSamples.ts'
// 3.567：报文框标准编辑动作（撤销/剪切/复制/粘贴/全选）的唯一实现
import { formatPacketJsonText } from '@/components/js/utils/packetJsonFormat'
import { buildEditMenuItems, preparePacketContextMenu, type EditMenuItem } from '@/components/js/utils/httpEditMenu.ts'
// 2026-11-10：报文框右键 编码/解码 二级浮层（与「数据包重放」同一份实现，见 utils/packetCodecMenu.ts）
import { attachPacketCodecRows, detachPacketCodecRows } from '@/components/js/utils/packetCodecMenu.ts'
// 2026-11-10：默认请求包 / Host 识别与改写 / 原始报文解析 / 响应取体（纯函数，见 vulnTestPacket.ts）
import {
  DEFAULT_VULN_TEST_PACKET,
  parseHostFromRaw,
  applyHostToRaw,
  parseRawToRequestConfig,
  extractResponseBody,
} from '@/components/js/utils/vulnTest/vulnTestPacket.ts'
// 2026-11-10：返回包「渲染」预览（与重放模块同一份 HTML 构建实现）
import { buildReplayRenderHtml } from '@/components/js/htmlProcessor'


const { t } = useI18n()
const props = defineProps({
  VulnConf: {
    type: Object as () => any,
    default: () => ({ TestConfig: {} })
  }
})

// 验证类型：默认取 VulnConf.PocType
const vulnType = ref<string>('yaml')
watch(() => props.VulnConf?.PocType, (v: string) => {
  if (v) vulnType.value = v
}, { immediate: true })

// ===== 正在验证的漏洞标识（头部徽标，实时） =====
// 名称与唯一标识取自**当前选中（或被编辑）的那一篇漏洞**（父级 VulnConf）；
// 类型胶囊取自上面「验证类型」下拉 —— 用户切换 yaml/go/wasm 时立即反映。
const verifyingVulnName = computed<string>(() => String(props.VulnConf?.Name || '').trim())
const verifyingVulnIde = computed<string>(() => String(props.VulnConf?.VulnIde || '').trim())
const verifyTypeLabel = computed<string>(() => {
  const kind = vulnType.value === 'go' ? 'Go' : (vulnType.value === 'wasm' ? 'Wasm' : 'Yaml')
  return t('VulnTest.Template.' + kind)
})

// ===== 请求包下拉：按 POC 请求数量显示 第 N 个请求包 =====
const requestOptions = computed(() => {
  const configs = props.VulnConf?.RequestConfigs || []
  if (!configs.length) return [{ index: 0, label: t('VulnTest.Field.RequestPacketPassive') }]
  return configs.map((_rc: any, i: number) => ({ index: i, label: t('common.requestPacketN', { n: i + 1 }) }))
})
const selectedRequestIndex = ref(0)

// 从 RequestConfig 构造原始请求报文
function buildRawRequestFromConfig(rc: any): string {
  const lines: string[] = []
  lines.push(`${rc.Method || 'GET'} ${rc.Url || '/'} HTTP/1.1`)
  const headers = String(rc.Headers || '').split('\n').map((l: string) => l.trim()).filter(Boolean)
  for (const h of headers) lines.push(h)
  lines.push('')
  if (rc.PostData) lines.push(rc.PostData)
  return lines.join('\r\n')
}

// 选择某个请求包时，把对应 RequestConfig 载入请求编辑器
watch(selectedRequestIndex, (idx: number) => {
  const configs = props.VulnConf?.RequestConfigs || []
  if (idx >= 0 && idx < configs.length) {
    const raw = buildRawRequestFromConfig(configs[idx])
    // 切换的是"原始包"：导航回到第 0 项，避免停留在某个实际包上误同步
    navIndex.value = 0
    if (props.VulnConf.TestConfig) props.VulnConf.TestConfig.RequestData = raw
    if (editorReq) applyReqText(raw)
  }
})

// ===== 引擎节点列表（来自控制器 GuiConfig.ScanNodeArr，Source==2 扫描节点）=====
const engineNodes = ref<any[]>([])
const onlineNodes = computed(() =>
    engineNodes.value.filter((n: any) => n.NodeStatus === 'online' || n.NodeStatus === 2 || n.NodeStatus === '2')
)
// 引擎下拉默认选中第一个在线节点（2026-11-10，用户需求）：此前恒空要求用户手动点开刷新再选，
// 现在在线节点一到就自动选第一个（用户仍可手动换）。
watch(onlineNodes, (nodes: any[]) => {
  const tc = props.VulnConf?.TestConfig
  if (tc && !tc.EngineNode && nodes.length) tc.EngineNode = nodes[0].NodeUUID
}, { immediate: true })

// ===== 数据包展示状态 =====
const activeTab = ref<'request' | 'response' | 'RunResult'>('request')
const isSplitView = ref<boolean>(false)
const reqMode = ref<'normal' | 'hex'>('normal')
const resMode = ref<'normal' | 'hex'>('normal')
const leftPaneFlex = ref<string>('1 1 50%')
const rightPaneFlex = ref<string>('1 1 50%')

const reqEditorComp = ref<any>(null)
const resEditorComp = ref<any>(null)
let editorReq: any = null
let editorRes: any = null
// 请求/响应各自装载状态（2026-10-21）：大文本分块插入期间在对应报文框上方显示细进度条
const { loading: reqLoading, begin: beginReqLoad } = usePacketSideLoading()
const { loading: resLoading, begin: beginResLoad } = usePacketSideLoading()

const reqBytes = computed(() => latin1ToBytes(editorReq ? editorReq.getValue() : ''))
// 响应只读展示：Hex 必须拿**完整** ResponseData（编辑器里可能只是展示前缀）
const resBytes = computed(() => latin1ToBytes(props.VulnConf?.TestConfig?.ResponseData || (editorRes ? editorRes.getValue() : '')))

// 请求包文本镜像（2026-11-10）：编辑器内容不是响应式的，而"请求主机"胶囊要实时跟随
// Host 头变化 —— 所有装载请求文本的路径（applyReqText / onReqBytesChange）都同步它。
const reqTextRef = ref<string>('')

// 响应完整展示（不截断）：超 2MB 分块插入，避免主线程一次性建大文档
const PROGRESSIVE_MIN_CHARS = 2 * 1024 * 1024
async function applyResText(text: string): Promise<void> {
  if (!editorRes) return
  const s = String(text || '')
  if (s.length <= PROGRESSIVE_MIN_CHARS) { editorRes.setValue(s); return }
  const done = beginResLoad()
  try { await editorRes.setValueProgressive?.(s) } finally { done() }
}
async function applyReqText(text: string): Promise<void> {
  reqTextRef.value = String(text || '')
  if (!editorReq) return
  const s = String(text || '')
  if (s.length <= PROGRESSIVE_MIN_CHARS) { editorReq.setValue(s); return }
  const done = beginReqLoad()
  try { await editorReq.setValueProgressive?.(s) } finally { done() }
}

/** PacketEditor 的 bytes-change：编辑后同步回 TestConfig（与旧 onBytesChange 同口径）。
 *  ⚠️ 包导航查看"实际发送包"时（navIndex>0）编辑器里是**实际包**，不能同步回 TestConfig.RequestData
 *  —— 那是用户的原始包（回到"原始包"导航项才允许编辑同步）。 */
function onReqBytesChange(_bytes: Uint8Array, text: string): void {
  reqTextRef.value = text
  if (navIndex.value === 0 && props.VulnConf.TestConfig) props.VulnConf.TestConfig.RequestData = text
}
function onResBytesChange(_bytes: Uint8Array, text: string): void {
  if (props.VulnConf.TestConfig) props.VulnConf.TestConfig.ResponseData = text
}

// ── 请求主机胶囊（2026-11-10）：自动识别 + 双击编辑 ─────────────────────────
const targetHost = computed<string>(() => parseHostFromRaw(reqTextRef.value))
const hostEditing = ref<boolean>(false)
const hostDraft = ref<string>('')
const hostInputEl = ref<any>(null)
function startHostEdit(): void {
  hostDraft.value = targetHost.value
  hostEditing.value = true
  nextTick(() => hostInputEl.value?.focus?.())
}
function cancelHostEdit(): void { hostEditing.value = false }
function commitHostEdit(): void {
  if (!hostEditing.value) return
  hostEditing.value = false
  const host = String(hostDraft.value || '').trim()
  if (!host || host === targetHost.value) return // 没改 / 清空：不动报文
  // 提交口径：同步改写请求包里的 Host 头（请求行之后原位替换或插入），再回填编辑器
  const next = applyHostToRaw(reqTextRef.value, host)
  if (navIndex.value === 0 && props.VulnConf.TestConfig) props.VulnConf.TestConfig.RequestData = next
  applyReqText(next)
}

// ── 包导航（2026-11-10，用户需求：上一个包/下一个包）────────────────────────
// navItems[0] = 原始包（用户编辑的那份；未直接发送），其后为一次运行**实际发出**的每个包
// （节点回传 Exchanges，按模板请求步骤顺序）。多组请求包/payload 多趟一次全跑，这里逐个查看。
const exchanges = ref<any[]>([])
const navIndex = ref<number>(0)
const navItems = computed<any[]>(() => {
  const list: any[] = [{ isOriginal: true, exchange: null }]
  for (const ex of exchanges.value) list.push({ isOriginal: false, exchange: ex })
  return list
})
const currentIsOriginal = computed<boolean>(() => !!navItems.value[navIndex.value]?.isOriginal)
const navLabel = computed<string>(() => t('VulnTest.Label.PacketOf', { n: navIndex.value + 1, total: navItems.value.length }))
function navPrev(): void { if (navIndex.value > 0) void loadNavItem(navIndex.value - 1) }
function navNext(): void { if (navIndex.value < navItems.value.length - 1) void loadNavItem(navIndex.value + 1) }

/** 原始包配对的响应包：判定包（匹配证据里 HitResponseIndex 指向的那个），没有判定包用第一个实际响应 */
const judgeExchange = computed<any>(() => {
  const evs: any[] = lastRun.value?.MatchEvidence || []
  const hitIdx = evs.find((e: any) => e.Hit && typeof e.HitResponseIndex === 'number' && e.HitResponseIndex >= 0)?.HitResponseIndex
  if (typeof hitIdx === 'number' && exchanges.value[hitIdx]) return exchanges.value[hitIdx]
  return exchanges.value.find((e: any) => e.Response) || null
})
const judgeExchangeTip = computed<string>(() => {
  const ex: any = judgeExchange.value || {}
  return t('VulnTest.Status.JudgePacketTip', { url: ex.URL || '' })
})

/** 切到某个导航项：装载请求/响应文本 + 状态栏 + 高亮 + 渲染预览 */
async function loadNavItem(i: number): Promise<void> {
  navIndex.value = i
  const item = navItems.value[i]
  if (!item) return
  clearHitKeywordMarks()
  if (item.isOriginal) {
    // 原始包：请求显示用户编辑的原文（编辑同步恢复）；响应用"判定包"的响应
    await applyReqText(props.VulnConf?.TestConfig?.RequestData || '')
    await applyResText(judgeExchange.value?.Response || '')
  } else {
    const ex = item.exchange
    await applyReqText(ex?.Request || '')
    await applyResText(ex?.Response || '')
  }
  applyHitKeywordMarks()
  refreshRenderPreview()
  nextTick(() => { editorReq?.updateHeight(); editorRes?.updateHeight() })
}

// ── 数据包状态栏（2026-11-10，用户需求：状态码/请求长度/返回长度/请求用时）────────
const curNavMeta = computed<{ method: string; url: string }>(() => {
  const item = navItems.value[navIndex.value]
  const ex: any = item?.isOriginal ? null : item?.exchange
  if (!ex) {
    // 原始包：方法/路径取编辑器请求行
    const m = /^([A-Za-z]+)[ \t]+(\S+)/.exec(String(reqTextRef.value || '').trim())
    return { method: m?.[1] || '', url: m?.[2] || '' }
  }
  return { method: ex.Method || '', url: ex.URL || '' }
})
const reqLenText = computed<string>(() => formatByteLen(reqBytes.value.length))
const respStatusCode = computed<string>(() => {
  const item = navItems.value[navIndex.value]
  const ex: any = item?.isOriginal ? judgeExchange.value : item?.exchange
  if (!ex) return '—'
  return ex.StatusCode ? String(ex.StatusCode) : t('VulnTest.Status.NoResponse')
})
const respStatusCls = computed<string>(() => {
  const s = respStatusCode.value
  if (/^2/.test(s)) return 'is-2xx'
  if (/^3/.test(s)) return 'is-3xx'
  if (/^4/.test(s)) return 'is-4xx'
  if (/^5/.test(s)) return 'is-5xx'
  return ''
})
const respLenText = computed<string>(() => {
  const item = navItems.value[navIndex.value]
  const ex: any = item?.isOriginal ? judgeExchange.value : item?.exchange
  if (ex?.RespBytes) return formatByteLen(ex.RespBytes)
  if (ex?.Response) return formatByteLen(latin1ToBytes(ex.Response).length)
  return '—'
})
const respTimeText = computed<string>(() => {
  const item = navItems.value[navIndex.value]
  const ex: any = item?.isOriginal ? judgeExchange.value : item?.exchange
  return ex?.TimeMs != null ? `${ex.TimeMs} ms` : '—'
})
function formatByteLen(n: number): string {
  if (!n || n <= 0) return '—'
  if (n < 1024) return n + ' B'
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB'
  return (n / 1024 / 1024).toFixed(2) + ' MB'
}

// ── 返回包渲染预览（2026-11-10，用户需求：Hex 后方加渲染）────────────────────
const resRenderHtml = ref<string>('')
function toggleResRender(): void {
  resMode.value = resMode.value === 'render' ? 'normal' : 'render'
  if (resMode.value === 'render') refreshRenderPreview()
  nextTick(() => editorRes?.updateHeight())
}
function refreshRenderPreview(): void {
  if (resMode.value !== 'render') return
  const item = navItems.value[navIndex.value]
  const ex: any = item?.isOriginal ? judgeExchange.value : item?.exchange
  const rawResp: string = ex?.Response || ''
  if (!rawResp.trim()) { resRenderHtml.value = ''; return }
  // 与重放模块同一份构建实现（HTML 直渲 / 非文本包 <pre>）。
  // 2026-12-06（用户报障同类问题）：图片响应（Content-Type: image/*）渲染成图片。返回包是节点按**文本**
  // 回传的（Go string 经 JSON），图片字节按 UTF-8 口径还原——非法 UTF-8 字节在序列化时已被替换成
  // U+FFFD 的从文本还原不回来：构建器给明确提示，而不是把乱码当页面内容或拼出破图。
  resRenderHtml.value = buildReplayRenderHtml(rawResp, reqTextRef.value, false, undefined,
    { textEncoding: 'utf8', lossyHint: t('common.renderImageLossy') })
}

// ── 命中关键字金黄高亮（2026-11-10）：节点回传 HitKeywords，在返回包里 markText ────
let kwMarkers: any[] = []
function clearHitKeywordMarks(): void {
  const list = kwMarkers
  kwMarkers = []
  const cm: any = editorRes?.getEditor?.() || null
  if (!cm) return
  const run = () => { for (const m of list) { try { m.clear() } catch { /* 已失效忽略 */ } } }
  if (typeof cm.operation === 'function') cm.operation(run); else run()
}
function applyHitKeywordMarks(): void {
  const keywords: string[] = lastRun.value?.HitKeywords || []
  const cm: any = editorRes?.getEditor?.() || null
  if (!cm || !keywords.length) return
  const text: string = cm.getValue() || ''
  if (!text || text.length > 2 * 1024 * 1024) return
  const run = () => {
    for (const kw of keywords) {
      const k = String(kw || '')
      if (!k) continue
      let idx = 0
      while ((idx = text.indexOf(k, idx)) !== -1) {
        try {
          kwMarkers.push(cm.markText(cm.posFromIndex(idx), cm.posFromIndex(idx + k.length), {
            className: 'sensitive-hit-gold',
            css: 'background:#ffd900;color:#713f12;border-radius:2px;',
          }))
        } catch { /* 标记失败忽略 */ }
        idx += k.length
      }
    }
  }
  if (typeof cm.operation === 'function') cm.operation(run); else run()
}

// ── 报文右键「发送到重放 / 发送到爆破列表」（3.538）+ 标准编辑动作（3.567）──
const pktCtx = ref({ show: false, x: 0, y: 0 })
/** 右键落在哪一侧（决定编辑动作作用于哪个编辑器；响应侧只读 ⇒ 撤销/剪切/粘贴置灰） */
const pktCtxTarget = ref<'req' | 'resp'>('req')

/** 标准编辑动作（撤销 剪切·复制·粘贴 全选）——命令实现全应用唯一一份，见 utils/httpEditMenu.ts */
const pktEditItems = computed<EditMenuItem[]>(() => {
  void pktCtx.value.show // 每次打开都重算实时选区/撤销栈（否则同一侧再次打开会读到上次缓存）
  const inst: any = pktCtxTarget.value === 'resp' ? editorRes : editorReq
  const cm: any = inst?.getEditor?.() || null
  let canUndo = false
  try { canUndo = !!cm && cm.historySize().undo > 0 } catch { /* 读不到就当没有 */ }
  // 只读与否取自编辑器自身：PacketEditor 暴露 getReadonly()（内部是 useHttpEditor 的 isReadonly）
  const readonly = typeof inst?.getReadonly === 'function' ? !!inst.getReadonly() : !!inst?.isReadonly?.value
  return buildEditMenuItems(cm, t, { readonly, canUndo })
})

/** 点选标准编辑项：先关菜单再执行（动作里可能再 focus 编辑器） */
function pickEditItem(it: EditMenuItem): void {
  if (it.disabled) return
  pktCtx.value.show = false
  it.run()
}

function openPktCtxMenu(e: MouseEvent, target: 'req' | 'resp' = 'req'): void {
  // 2026-12-17：已有选区保留（编码/解码/剪切/复制都作用于它）；无选区才把光标移到右键处
  const inst: any = target === 'resp' ? editorRes : editorReq
  preparePacketContextMenu(inst?.getEditor?.(), e)
  pktCtxTarget.value = target
  pktCtx.value = { show: true, x: e.clientX, y: e.clientY }
  window.addEventListener('click', closePktCtxMenu, { once: true })
  window.addEventListener('contextmenu', closePktCtxMenu, { once: true })
}
function closePktCtxMenu(): void {
  pktCtx.value.show = false
  // 编解码二级浮层/单例清理（与重放模块同口径）
  detachPacketCodecRows()
  window.removeEventListener('click', closePktCtxMenu)
  window.removeEventListener('contextmenu', closePktCtxMenu)
}
onUnmounted(closePktCtxMenu)

// 菜单打开后挂 编码/解码 二级浮层（2026-11-10，用户需求：右键支持重放同款编解码）。
// 菜单在 v-if 里每次打开重建 DOM ⇒ 每次都要重新 attach（nextTick 后），与重放同款时序。
const pktCtxMenuEl = ref<any>(null)
watch(() => pktCtx.value.show, (show: boolean) => {
  if (!show) { detachPacketCodecRows(); return }
  nextTick(() => {
    if (!pktCtxMenuEl.value) return
    attachPacketCodecRows(pktCtxMenuEl.value, {
      getCm: () => (pktCtxTarget.value === 'resp' ? editorRes : editorReq)?.getEditor?.() || null,
      isEnabled: () => {
        const inst: any = pktCtxTarget.value === 'resp' ? editorRes : editorReq
        const cm: any = inst?.getEditor?.() || null
        const readonly: boolean = typeof inst?.getReadonly === 'function' ? !!inst.getReadonly() : !!inst?.isReadonly?.value
        return !!cm && !readonly && !!(cm.somethingSelected && cm.somethingSelected())
      },
      onPick: () => { pktCtx.value.show = false },
    })
  })
})

/** 当前请求编辑器文本（空 → 提示） */
function pktCtxRequestText(): string {
  const text = String(editorReq?.getValue() || '').trim()
  if (!text) $alert.warning(t('common.tip'), t('Replay.Alert.NothingToSend'))
  return text
}

/** 格式化/还原 JSON（2026-11-07）：作用于右键所在侧编辑器，Header 原样保留只处理 Body */
function pktCtxFormatJson(): void {
  pktCtx.value.show = false
  const inst: any = pktCtxTarget.value === 'resp' ? editorRes : editorReq
  if (!inst?.getValue) return
  const r = formatPacketJsonText(inst.getValue() || '')
  if (!r) return // 非 JSON：静默忽略（与重放模块一致，不弹窗）
  inst.setValue(r.text)
}

/** 当前请求的真实连接地址（2026-12-03）：本面板的报文来自 POC 试跑，除报文 Host 头外
 *  无独立"真实地址"字段 —— 取 Host 头显式带上下行（与重放接收端的兜底口径一致）；
 *  显式带上后重放/爆破侧不再各猜一遍。 */
function pktCtxRealHost(): string {
  const m = String(editorReq?.getValue() || '').match(/^Host:[ \t]*(.+?)[ \t]*$/im)
  return m ? m[1].trim() : ''
}

function pktCtxSendReplay(): void {
  pktCtx.value.show = false
  const text = pktCtxRequestText()
  if (!text) return
  eventBus.emit('newTask:sendToReplayRaw', {
    Domain: pktCtxRealHost(),
    Method: parseMethodFromRequest(text) || 'GET',
    requestText: text,
    rawBase64: textToBase64(text),
  })
  window.dispatchEvent(new CustomEvent('ai-goto-replay')) // 切到「数据包重放」页签并选中新包（2026-10-31）
  $alert.success(t('NewWebTask.InterceptReplayTitle'), t('NewWebTask.InterceptReplaySent'), 2500)
}

function pktCtxSendBrute(): void {
  pktCtx.value.show = false
  const text = pktCtxRequestText()
  if (!text) return
  sendPacketToBrute({ requestText: text, rawBase64: textToBase64(text), Domain: pktCtxRealHost() })
  $alert.success(t('NewWebTask.InterceptBruteTitle'), t('NewWebTask.InterceptBruteSent'), 2500)
}

function setActiveTab(tab: 'request' | 'response' | 'RunResult'): void {
  activeTab.value = tab
  if (tab === 'RunResult') {
    isSplitView.value = false // 切换到运行结果时取消分屏模式
  }
  nextTick(() => {
    editorReq?.updateHeight()
    editorRes?.updateHeight()
  })
}

function toggleSplitView(): void {
  isSplitView.value = !isSplitView.value
  if (isSplitView.value && activeTab.value === 'RunResult') {
    activeTab.value = 'request'
  }
  nextTick(() => { editorReq?.updateHeight(); editorRes?.updateHeight() })
}

function toggleReqHex(): void { reqMode.value = reqMode.value === 'hex' ? 'normal' : 'hex'; nextTick(() => editorReq?.updateHeight()) }
function toggleResHex(): void { resMode.value = resMode.value === 'hex' ? 'normal' : 'hex'; nextTick(() => editorRes?.updateHeight()) }

/**
 * 「载入示例」报文轮询游标（2026-10-10 用户需求：每点一次换一种 POST 示例，一直循环）。
 * 放在 setup 作用域而不是组件状态：本面板用 `v-show` 常驻挂载，会话内不会重建，累加即可；
 * 也不需要响应式（没有任何地方渲染它）。
 * ⚠️ 必须在 loadSample **之前**声明 —— 声明在函数体里就每次都从第一种开始。
 */
let sampleIdx = 0

/**
 * 载入示例报文：表单提交 → JSON → 文件上传 → XML，点满一圈回到第一个。
 * 样例文本（含 Content-Length 自动计算）在 `js/utils/vulnTest/vulnTestSamples.ts`（有单测钉住）。
 * ⚠️ 写回必须**同时**改编辑器与 `TestConfig.RequestData`：`useHttpEditor.setValue` 的 change
 *    事件 origin 是 'setValue'，会被 onBytesChange 跳过，只改编辑器会丢数据。
 */
function loadSample(): void {
  const picked = nextVulnTestSample(sampleIdx)
  sampleIdx = picked.index
  // 示例写的是"原始包"：切回导航第 0 项，保证后续编辑同步与 Host 识别都作用在原始包上
  navIndex.value = 0
  if (props.VulnConf.TestConfig) props.VulnConf.TestConfig.RequestData = picked.text
  applyReqText(picked.text)
}

function startHorizontalDrag(event: MouseEvent): void {
  const container = (event.target as HTMLElement).parentElement as HTMLElement
  const totalW = container.getBoundingClientRect().width - 5
  let lastX = event.clientX
  function onMove(e: MouseEvent): void {
    const delta = e.clientX - lastX
    lastX = e.clientX
    const leftEl = container.querySelector('.vuln-pkt-pane:first-child') as HTMLElement
    const rightEl = container.querySelector('.vuln-pkt-pane:last-child') as HTMLElement
    if (!leftEl || !rightEl) return
    const newLeftW = Math.max(150, Math.min(totalW - 150, leftEl.getBoundingClientRect().width + delta))
    leftEl.style.flex = `0 0 ${newLeftW}px`
    rightEl.style.flex = `0 0 ${totalW - newLeftW}px`
    editorReq?.updateHeight(); editorRes?.updateHeight()
  }
  function onUp(): void {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup', onUp)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
  }
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup', onUp)
}

// ===== 运行结果 =====
const runState = ref<'idle' | 'running' | 'success' | 'error'>('idle')
// 2026-09-19：初始值留空、挂载时再取（原在 setup 顶层求值，切语言后不重译，见 CLAUDE.md 3.193）
const runStatusText = ref('')
const runResultLines = ref<string[]>([])
// 2026-11-10：节点回传的完整结果体（胶囊/错误横幅/匹配判定/命中关键字的数据源）
const lastRun = ref<any>(null)
function logLine(msg: string): void { runResultLines.value.push(msg) }

/** 摘要胶囊（2026-11-10）：运行结果/是否命中/HTTP 请求数/总用时/命中 Payload */
const runSummary = computed<Array<{ label: string; value: string; cls: string }>>(() => {
  const r = lastRun.value
  if (!r) return []
  const arr: Array<{ label: string; value: string; cls: string }> = [{
    label: t('VulnTest.Caps.Result'),
    value: r.Success ? t('VulnTest.Status.ResultOk') : t('VulnTest.Status.ResultFail'),
    cls: r.Success ? 'is-ok' : 'is-no',
  }, {
    label: t('VulnTest.Caps.Hit'),
    value: r.Found ? t('VulnTest.Status.HitYes') : t('VulnTest.Status.HitNo'),
    cls: r.Found ? 'is-ok' : 'is-no',
  }, {
    label: t('VulnTest.Caps.HttpCount'),
    value: String(r.HttpCount || 0),
    cls: '',
  }]
  if (r.TotalMs) arr.push({ label: t('VulnTest.Status.TotalTime'), value: `${r.TotalMs} ms`, cls: '' })
  if (r.HitPayload) arr.push({ label: t('VulnTest.Status.HitPayloadCaps'), value: r.HitPayload, cls: 'is-payload' })
  return arr
})
/** 逐条匹配规则判定留痕（节点回传；go/wasm 模板无匹配阶段为空） */
const matchEvidence = computed<any[]>(() => lastRun.value?.MatchEvidence || [])
const runFindings = computed<any[]>(() => lastRun.value?.Findings || [])
const hasRunOutput = computed<boolean>(() =>
  runResultLines.value.length > 0 || runSummary.value.length > 0 || matchEvidence.value.length > 0 || runFindings.value.length > 0
)

function loadEngines(): void {
  // 向控制器按需请求推送设置配置（刷新在线引擎节点列表）
  const req = { CommandA: 'GetGuiConfig', Data: {} }
  window.api?.TcpSend('MainGui', req.CommandA, '', '', JSON.stringify(req))
}

function runTest(): void {
  // 运行前主动刷新一次引擎节点列表
  loadEngines()

  // WASM 模板：未签名/未构建时提示先签名
  if (vulnType.value === 'wasm') {
    const status = props.VulnConf?.SignStatus || 'unsigned'
    if (status !== 'verified') {
      runState.value = 'error'
      runStatusText.value = status === 'unsigned'
          ? t('VulnTest.Warn.WasmUnsigned')
          : t('VulnTest.Warn.WasmSignInvalid')
      setActiveTab('RunResult')
      return
    }
    if (!props.VulnConf?.VulnIde) {
      runState.value = 'error'; runStatusText.value = t('VulnTest.Error.MissingVulnIde')
      setActiveTab('RunResult')
      return
    }
  }

  const node = props.VulnConf.TestConfig.EngineNode
  if (!node) {
    runState.value = 'error'; runStatusText.value = t('VulnTest.Error.NoEngineNode')
    setActiveTab('RunResult') // 发生错误时切到运行结果标签
    return
  }

  // 运行测试时，自动切换到“运行结果”Tab
  setActiveTab('RunResult')

  // yaml 且模板**没有配置请求步骤**时，把请求包框里手敲的报文合成一步请求（2026-11-10）：
  // 扫描节点按模板的 RequestConfigs 逐步执行，空步骤直接报"没有配置请求步骤"
  // （实测症状：运行失败 / HTTP 请求数 0 / 不知道为什么）。
  if (vulnType.value === 'yaml' && !(props.VulnConf.RequestConfigs || []).length) {
    const parsed = parseRawToRequestConfig(props.VulnConf.TestConfig.RequestData || '')
    if (parsed) props.VulnConf.RequestConfigs = [parsed]
  }

  runState.value = 'running'; runStatusText.value = t('VulnTest.Status.Running')
  runResultLines.value = []
  logLine(`[${new Date().toLocaleTimeString()}] ${t('VulnTest.Status.Sent', { type: vulnType.value, node: node })}`)

  const payload = {
    CommandA: 'RunPocTest',
    Data: {
      PocType: vulnType.value,
      VulnIde: props.VulnConf.VulnIde || '',
      GoSource: props.VulnConf.GoSource || '',
      VulnForm: vulnType.value === 'yaml' ? props.VulnConf : null,
      RequestData: props.VulnConf.TestConfig.RequestData || '',
      RequestIndex: selectedRequestIndex.value,
      TargetURL: '',
      Timeout: 30,
      ForceHttps: !!props.VulnConf.TestConfig.ForceHttps,
      EngineNode: node,
      // 逐包回传（2026-11-10）：GUI 需要实际发送的请求/响应原文做"上一个包/下一个包"浏览
      // 与返回包展示；单报文回传上限 64KB（默认 8KB 对完整响应展示偏小）。
      WantExchanges: true,
      MaxExchangeBytes: 64 * 1024,
    }
  }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}

function clearTest(): void {
  if (props.VulnConf.TestConfig) {
    props.VulnConf.TestConfig.RequestData = ''
    props.VulnConf.TestConfig.ResponseData = ''
  }
  clearHitKeywordMarks()
  editorReq?.setValue(''); editorRes?.setValue('')
  exchanges.value = []; navIndex.value = 0
  lastRun.value = null
  resRenderHtml.value = ''
  reqTextRef.value = ''
  runResultLines.value = []; runState.value = 'idle'; runStatusText.value = t('VulnTpl.Status.Ready')
}

function onRunPocTestResult(_c1: string, commStr2: string, _c3: string, _c4: string, _src: string, data: any) {
  if (commStr2 !== 'RunPocTestResult') return
  if (!data) return
  let msg: any = data
  if (typeof data === 'string') {
    try { msg = JSON.parse(data) } catch { /* ignore */ }
  }
  const body = msg?.Data ?? msg ?? {}
  if (!body || typeof body !== 'object') return

  runState.value = body.Success ? 'success' : 'error'
  runStatusText.value = body.Success
      ? t('VulnTest.Status.HitSummary', {
          hit: body.Found ? t('VulnTest.Status.HitVuln') : t('VulnTest.Status.NoHit'),
          count: body.HttpCount || 0,
        })
      : t('VulnTest.Status.RunFailed')

  // 完整结果体（2026-11-10）：摘要胶囊/错误横幅/匹配规则判定/命中高亮的数据源
  lastRun.value = body
  exchanges.value = Array.isArray(body.Exchanges) ? body.Exchanges : []
  navIndex.value = 0

  runResultLines.value = []
  logLine(`[${new Date().toLocaleTimeString()}] ${t('VulnTest.Status.Finished', { result: body.Success ? t('VulnTest.Status.ResultOk') : t('VulnTest.Status.ResultFail') })}`)
  const logs = body.Logs || []
  if (logs.length) {
    logLine(t('VulnTest.Label.PocLog'))
    logs.forEach((l: string) => logLine(`    ${l}`))
  }

  // 返回包更新修复（2026-11-10 根因）：此前前端读 body 里不存在的 ResponseData 字段——
  // 逐包数据在 body.Exchanges 里且 GUI 从未申请（WantExchanges 恒 false）⇒ 返回包永远是占位符。
  // 现在导航到"原始包"，返回包装载**判定包**（命中证据指向的响应；无判定则第一个实际响应）。
  if (props.VulnConf.TestConfig && judgeExchange.value?.Response) {
    props.VulnConf.TestConfig.ResponseData = judgeExchange.value.Response
  }
  void loadNavItem(0).then(() => {
    // 命中关键字金黄高亮（节点回传 HitKeywords）
    applyHitKeywordMarks()
    refreshRenderPreview()
  })
}

function onGetSetConfig(_c1: string, commStr2: string, _c3: string, _c4: string, _src: string, data: any) {
  if (commStr2 !== 'GetSetConfig') return
  if (!data) return
  let msg: any = data
  // 2026-11-07 修复（用户报障：引擎下拉恒"暂无在线节点"）：tcpBus 广播的回包是二进制
  //（Uint8Array/ArrayBuffer），此前只处理 string 分支 ⇒ UUIDConf 取不到 ⇒ engineNodes 恒空。
  // 解码口径与引擎节点管理页（ScanSetting）一致：new Uint8Array(data) + TextDecoder。
  if (typeof data === 'string') {
    try { msg = JSON.parse(data) } catch { return }
  } else {
    // Uint8Array / ArrayBuffer / number[] 统一按字节解码（与 ScanSetting 同口径）
    try { msg = JSON.parse(new TextDecoder('utf-8').decode(new Uint8Array(data as any))) } catch { return }
  }
  const confData = msg?.Data ?? msg
  const uuidConf = confData?.UUIDConf ?? confData
  const guiConf = uuidConf?.GuiConfig
  const nodes = guiConf?.ScanNodeArr
  if (Array.isArray(nodes)) engineNodes.value = nodes
}

let unsubscribe: (() => void) | null = null
let unsubscribeCfg: (() => void) | null = null

onMounted(async () => {
  runStatusText.value = t('VulnTpl.Status.Ready')
  unsubscribe = tcpBus.on('RunPocTestResult', onRunPocTestResult, false)
  unsubscribeCfg = tcpBus.on('GetSetConfig', onGetSetConfig, true)
  loadEngines() // 挂载时主动拉取一次在线引擎节点

  await nextTick()
  editorReq = reqEditorComp.value
  editorRes = resEditorComp.value
  // auto-create=false：与迁移前一致，先显式创建再灌初始值，避免 setValue 落到未创建的编辑器上
  await Promise.all([editorReq?.createEditor?.(), editorRes?.createEditor?.()])
  if (props.VulnConf.TestConfig) {
    // 默认请求包（2026-11-10，用户需求）：请求包/返回包要有默认数据包，Host 指向 127.0.0.1。
    // 仅在**没有任何已有内容**时灌入（切回来/已有编辑内容不覆盖）。
    if (!String(props.VulnConf.TestConfig.RequestData || '').trim()) {
      props.VulnConf.TestConfig.RequestData = DEFAULT_VULN_TEST_PACKET
    }
    applyReqText(props.VulnConf.TestConfig.RequestData || '')
    applyResText(props.VulnConf.TestConfig.ResponseData || '')
  }
})

onUnmounted(() => {
  // PacketEditor 在自身 onBeforeUnmount 里销毁 CodeMirror，这里不重复销毁
  if (unsubscribe) unsubscribe()
  if (unsubscribeCfg) unsubscribeCfg()
})
</script>

<!-- ⚠️ 两个外部样式表必须用 <style src="..."> 引入，**不要改回 `<style scoped>{ @import ... }`**（2026-10-10 实测修复）：
     `<style scoped>` 里的 `@import` 内容**不参与 scoped 转换**（Vue 只转换本 SFC 内直接书写的规则，
     @import 由构建链在更晚的阶段内联）⇒ 那份 CSS 里的 `:deep(.json-key-highlight)` 会**原样残留**
     到产物里，而 `:deep()` 不是合法伪类 ⇒ 整条规则被浏览器丢弃。
     后果：HTTP 方法红胶囊、JSON 键/值着色、Cookie·POST 参数着色、CodeMirror 行号边距**全部失效**
     （表现就是"测试验证里的数据包没有重放模块那种高亮"）。
     「数据包重放」「爆破列表」「扫描URL」「Hook 流量」等模块一律用下面的写法，这里与它们对齐。
     2026-10-21：报文框已改由通用 PacketEditor 组件承载，HlightHttpEditor.css 由组件自身
     import（scoped），本文件不再重复引入。 -->
<style src="@/components/css/VulnList/VulnTestConfig.css" scoped></style>
<style scoped>

/* 强制外层及各层级容器铺满垂直高度 */
.vuln-list-test-content {
  width: 100%;
  height: 100%;
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  overflow: hidden;
}
.vuln-list-config-group-fill {
  width: 100%;
  display: flex;
  flex-direction: column;
  flex: 1;
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
}

.vuln-list-test-body {
  width: 100%;
  display: flex;
  flex-direction: column;
  flex: 1;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  box-sizing: border-box;
}

/*编辑器容器撑满 */
.vuln-pkt-editor {
  width: 100%;
  flex: 1;
  height: 100% !important;
  min-height: 0;
  box-sizing: border-box;
}

.vuln-pkt-pane {
  height: 100%;
}
.vuln-pkt-wrapper {
  height: 100%;
  position: relative;
}

/* 运行结果面板自适应铺满 */
/* 3. 运行结果面板自适应铺满 + 重置为浅色/通用界面主题风格 */
.vuln-list-run-result {
  width: 100%;
  flex: 1;
  height: 100%;
  display: flex;
  flex-direction: column;
  min-height: 0;
  box-sizing: border-box;
  background-color: var(--bg-primary, #ffffff); /* 替换原来的 #1e1e1e 黑色背景 */
  border: 1px solid var(--border-color, #e4e7ed); /* 使用统一浅色边框 */
  border-radius: 6px;
  overflow: hidden;
}

/* 运行结果头部标题栏 */
.vuln-list-run-result-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 16px;
  background-color: var(--bg-secondary, #f5f7fa);
  border-bottom: 1px solid var(--border-color, #e4e7ed);
}

.vuln-list-run-result-title {
  font-weight: 600;
  font-size: 13px;
  color: var(--text-primary, #303133);
}

/* 状态标签样式 */
.vuln-list-run-result-status {
  font-size: 12px;
  padding: 2px 10px;
  border-radius: 12px;
  font-weight: 500;
}
.run-status-idle {
  background-color: #f4f4f5;
  color: #909399;
}
.run-status-running {
  background-color: #e6f7ff;
  color: #1890ff;
  border: 1px solid #91d5ff;
}
.run-status-success {
  background-color: #f6ffed;
  color: #52c41a;
  border: 1px solid #b7eb8f;
}
.run-status-error {
  background-color: #fff2f0;
  color: #ff4d4f;
  border: 1px solid #ffccc7;
}

/* 运行日志输出区 */
.vuln-list-run-result-body {
  flex: 1;
  overflow-y: auto;
  min-height: 0;
  padding: 12px 16px;
  background-color: var(--bg-content, #fafafa);
  font-family: Consolas, Monaco, "Courier New", monospace;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-regular, #4e5969);
}

.vuln-list-run-line {
  white-space: pre-wrap;
  word-break: break-all;
  margin-bottom: 2px;
}

.vuln-list-run-empty {
  color: var(--text-placeholder, #a8abb2);
  text-align: center;
  margin-top: 40px;
  font-size: 13px;
}

/* 报文右键菜单（3.538）：发送到重放/爆破列表 */
.vtc-ctx {
  position: fixed;
  z-index: 9999;
  min-width: 150px;
  padding: 4px;
  background: var(--tss-panel, #fff);
  border: 1px solid var(--tss-border, #d8dee9);
  border-radius: 6px;
  box-shadow: 0 6px 20px rgba(0, 0, 0, .18);
}
.vtc-ctx-item {
  padding: 6px 12px;
  border-radius: 4px;
  font-size: 12.5px;
  color: var(--tss-fg, #1f2937);
  cursor: pointer;
  white-space: nowrap;
}
.vtc-ctx-item:hover { background: var(--tss-hover, #eef2ff); color: var(--tss-primary, #2563eb); }
.vtc-ctx-item.muted { color: var(--tss-fg-dim, #9ca3af); }
/* 行尾快捷键提示（3.567）：是**按键标识**不是自然语言 ⇒ 不进语言包，一律 Windows 口径 */
.vtc-ctx-key {
  margin-left: 10px; float: right;
  font-family: Consolas, Monaco, monospace; font-size: 11px;
  color: var(--tss-fg-dim, #9ca3af);
}
.vtc-ctx-item:hover .vtc-ctx-key { color: var(--tss-primary, #2563eb); opacity: .8; }
.vtc-ctx-sep { height: 1px; margin: 4px 6px; background: var(--tss-border, #e5e7eb); }
</style>