<!--
  文件名: BruteForce/BrutePacketTab.vue
  功能: 爆破列表 ① 数据包 —— 步骤工作台（3.506 链式）：每步一条报文模板 +
       提取器（从上一步响应取值供后续引用）+ 中止/判定；单步骤时与旧版一致。

  变量表示法：把选中的文本替换成 `§选中的内容§` 占位符（U+00A7，与 Burp 的 payload 标记
  同款字符）——**选中的内容本身就是变量名**（2026-10-06，3.498：不再自动命名为 v1/v2）。
  · 同一个报文可以设多个变量；同名 token 出现多次时按同一个 payload 替换；
  · 高亮由 CodeMirror overlay 实时着色（改动文本后立刻重算，不需要手工刷新）；
  · 「删除变量 / 清空变量」= 把模板里的 §名字§ 还原成名字本身（3.505：token 名即
    「设为变量」时的原始文本，回填即还原）；作用范围 = **全部步骤**（emit 给主模块处理）；
  · 编辑器右键菜单提供「设为变量 / 清空变量」快捷入口；
  · 试跑响应里选中一段值 → 右键「设为提取变量」→ 自动生成上下文锚定正则（3.506）。
-->
<template>
    <div class="bfp-root" @click.capture="closeCtxMenu($event)" @keydown.esc="onRootEsc">
    <div class="bfp-toolbar">
      <!-- 2026-10-31（用户需求）：按钮类功能统一用 TipBubble 气泡（悬停按钮即弹出说明），
           长文本提示不再平铺在工具栏上（原 bfp-hint 已并入「设为变量」气泡） -->
      <TipBubble :content="$t('Brute.Packet.Hint')">
        <button class="bfp-btn primary" :disabled="!selectionLen" @click="setSelectionAsVariable">
          {{ $t('Brute.Packet.Action.SetVar') }}
        </button>
      </TipBubble>
      <TipBubble :content="$t('Brute.Packet.Tip.ClearVars')">
        <button class="bfp-btn" @click="onClearVars" :disabled="variableNames.length === 0">
          {{ $t('Brute.Packet.Action.ClearVars') }}
        </button>
      </TipBubble>
      <TipBubble :content="$t('Brute.Packet.Action.SampleTip')">
        <button class="bfp-btn" @click="loadSample">{{ $t('Brute.Packet.Action.Sample') }}</button>
      </TipBubble>
      <!-- HTTP/HTTPS 开关 3.523 移到步骤条（按步骤独立）：每个步骤请求的域名可能不同 -->
      <span class="bfp-sel" v-if="selectionLen">{{ $t('Brute.Packet.Selected', { n: selectionLen }) }}</span>
    </div>

    <!-- 执行栏：扫描节点 / 爆破模式（全局设置，3.498 移到报文编辑器上方）；
         2026-10-31：每个字段配 HintIcon 气泡（干什么/有什么用/怎么用） -->
    <div class="bfp-runbar">
      <label class="bfp-runbar-label">{{ $t('Brute.Packet.Node') }}<HintIcon :text="$t('Brute.Packet.Tip.Node')" /></label>
      <select class="bfp-input bfp-runbar-node" v-model="settings.selectedNode">
        <option v-if="nodeArr.length === 0" value="" disabled>{{ $t('Brute.Node.None') }}</option>
        <option v-for="n in nodeArr" :key="n.NodeUUID" :value="n.NodeUUID">{{ n.NodeName }}—{{ n.NodeIP }}</option>
      </select>
      <!-- 多节点自动分布（2026-10-30，用户需求）：压力测试模式下勾选 = 控制器按目标自动分片到多个节点；
           不勾 = 只在选中节点上压测。最多节点数限定参与分片的节点上限。 -->
      <label class="bf-switch sm">
        <input type="checkbox" v-model="settings.multiNodeAuto" :disabled="running" />
        <span class="bf-switch-track"></span>
        <span class="bf-switch-label">{{ $t('Brute.Packet.MultiNodeAuto') }}</span>
      </label>
      <HintIcon :text="$t('Brute.Packet.MultiNodeTip')" />
      <template v-if="settings.multiNodeAuto">
        <label class="bfp-runbar-label">{{ $t('Brute.Packet.MaxNodes') }}<HintIcon :text="$t('Brute.Packet.Tip.MaxNodes')" /></label>
        <input class="bfp-input bfp-runbar-maxnodes" type="number" min="1" max="64" v-model.number="settings.maxNodes" :disabled="running" />
      </template>
      <label class="bfp-runbar-label">{{ $t('Brute.Packet.AttackMode') }}<HintIcon :text="modeHint" /></label>
      <select class="bfp-input bfp-runbar-mode" :value="attackMode" @change="onModeChange">
        <option value="pitchfork">{{ $t('Brute.AttackMode.pitchfork') }}</option>
        <option value="clusterBomb">{{ $t('Brute.AttackMode.clusterBomb') }}</option>
        <option value="sharedDict">{{ $t('Brute.AttackMode.sharedDict') }}</option>
        <option value="splitDict">{{ $t('Brute.AttackMode.splitDict') }}</option>
      </select>
      <!-- 按分隔符拆分：字典与分隔符在这里指定（使用同一字典的字典在②的「通用变量」上配置） -->
      <template v-if="attackMode === 'splitDict'">
        <label class="bfp-runbar-label">{{ $t('Brute.Packet.Source') }}<HintIcon :text="splitDictTip" /></label>
        <select class="bfp-input bfp-runbar-mode" v-model="settings.splitSourceId">
          <option value="">{{ $t('Brute.Payload.BindAuto') }}</option>
          <option v-for="s in sources" :key="s.id" :value="s.id">{{ s.id }} — {{ $t('Brute.Kind.' + s.kind) }}</option>
        </select>
        <label class="bfp-runbar-label">{{ $t('Brute.Packet.Delimiter') }}<HintIcon :text="$t('Brute.Packet.Tip.Delimiter')" /></label>
        <input class="bfp-input bfp-runbar-delim" v-model="settings.sharedDelimiter" :placeholder="$t('Brute.Ph.Delimiter')" />
      </template>
    </div>

    <!-- 步骤条（3.506）：Step N 切换 + 添加/删除 + 当前步骤的 仅一次/判定步 + 试跑 -->
    <div class="bfp-stepper">
      <button
          v-for="(s, i) in steps" :key="s.id"
          class="bfp-step-btn" :class="{ active: i === activeStep }"
          :title="$t('Brute.Step.TabHint', { n: i + 1 })"
          @click="switchStep(i)"
      >
        {{ $t('Brute.Step.Tab', { n: i + 1 }) }}
        <span v-if="s.once" class="bfp-step-flag">{{ $t('Brute.Step.Once') }}</span>
        <span v-if="s.judge" class="bfp-step-flag judge">{{ $t('Brute.Step.Judge') }}</span>
      </button>
      <TipBubble :content="$t('Brute.Step.AddStepHint')">
        <button class="bfp-btn" :disabled="running" @click="emit('add-step')">＋</button>
      </TipBubble>
      <TipBubble :content="$t('Brute.Step.DelStepHint')">
        <button class="bfp-btn" :disabled="running || steps.length <= 1" @click="emit('remove-step', activeStep)">×</button>
      </TipBubble>
      <label class="bf-switch">
        <input type="checkbox" :checked="curStep?.once" @change="emit('patch-step', activeStep, { once: ($event.target as HTMLInputElement).checked })" />
        <span class="bf-switch-track"></span>
        <span class="bf-switch-label">{{ $t('Brute.Step.Once') }}</span>
      </label>
      <HintIcon :text="$t('Brute.Step.OnceHint')" />
      <label class="bf-switch">
        <input type="checkbox" :checked="curStep?.judge" @change="emit('patch-step', activeStep, { judge: ($event.target as HTMLInputElement).checked })" />
        <span class="bf-switch-track"></span>
        <span class="bf-switch-label">{{ $t('Brute.Step.Judge') }}</span>
      </label>
      <HintIcon :text="$t('Brute.Step.JudgeHint')" />
      <span class="bfp-step-sp"></span>
      <!-- 3.523 HTTP/HTTPS 按步骤独立（从工具栏移入）：点击切换本步骤的协议 -->
      <TipBubble :content="$t('Brute.Step.HttpsTip')">
        <label
            class="bfp-https" :class="{ on: !!curStep?.isHttps }"
            @click.prevent="emit('patch-step', activeStep, { isHttps: !curStep?.isHttps })"
        >
          <input type="checkbox" :checked="!!curStep?.isHttps" style="display:none" />
          {{ curStep?.isHttps ? 'HTTPS' : 'HTTP' }}
        </label>
      </TipBubble>
      <!-- 2026-10-20：提示代理的配置入口（爆破请求统一走「全局出口代理」，2026-11-01 前叫安全测试代理地址） -->
      <TipDot :tip="$t('common.downstreamProxyTip')" />
      <!-- 3.523 Host 域名标签：自动显示本步骤报文里 Host 头解析出的域名[:端口]，双击就地编辑（域名+端口同一处） -->
      <TipBubble :content="$t('Brute.Step.HostEditTip')">
        <span class="bfp-host-tag" @dblclick="beginHostEdit">
          <template v-if="!hostEdit">{{ hostTag }}</template>
          <input
              v-else ref="hostInputRef" class="bfp-host-input" v-model="hostDraft"
              @keydown.enter.prevent="commitHostEdit"
              @keydown.esc.prevent="cancelHostEdit"
              @blur="commitHostEdit"
          />
        </span>
      </TipBubble>
      <!-- 二进制包标记（2026-10-09）：本步报文被识别为二进制（上传文件类）——
           编辑器文本是 latin1「字节透明」直显（1 字符 = 1 字节），发送时逐字节还原、
           不经 UTF-8 重编码、不做 CRLF 归一化；徽章让用户明白"为什么体里是乱码" -->
      <TipBubble :content="$t('Brute.Packet.BinaryTip')">
        <span v-if="curStep?.binary" class="bfp-bin-badge">
          {{ $t('Brute.Packet.BinaryBadge') }}
        </span>
      </TipBubble>
      <label class="bfp-step-opt">
        {{ $t('Brute.Step.StopIfNot') }}
        <HintIcon :text="$t('Brute.Step.StopHint')" />
        <input class="bfp-input bfp-step-stop" :value="curStep?.stopIfNot" :placeholder="$t('Brute.Ph.StopIfNot')"
               @change="emit('patch-step', activeStep, { stopIfNot: ($event.target as HTMLInputElement).value })" />
      </label>
      <!-- 试跑（3.509 强化：primary 醒目 + 闪电图标 + 气球提示说明用法） -->
      <TipBubble :content="$t('Brute.Step.DryRunHint')">
        <button class="bfp-btn primary bfp-dryrun" :disabled="dryRunning || !settings.selectedNode" @click="emit('dry-run')">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="margin-right:4px;vertical-align:-2px;">
            <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/>
          </svg>
          {{ dryRunning ? $t('Brute.Step.DryRunning') : $t('Brute.Step.DryRun') }}
        </button>
      </TipBubble>
    </div>

    <div class="bfp-main">
      <!-- 报文编辑器（CodeMirror，HTTP 语法高亮 + §变量§ 覆盖高亮）；右键 → 变量快捷菜单；
           悬停 §变量§ 弹气泡预览（3.516） -->
      <div class="bfp-editor-wrap" @contextmenu.prevent="openCtxMenu" @mousemove="onEditorHover" @mouseleave="hideHoverTip">
        <div class="bfp-editor-host">
          <textarea ref="editorRef" spellcheck="false"></textarea>
        </div>
        <!-- 试跑响应区上下分割条（3.529）：请求内容 ↔ 响应内容 之间拖动调高；响应区可拖到 0（无最小限制），高度记忆 -->
        <div v-if="curDryStep" class="bfp-resp-divider" title="" @mousedown.prevent="startRespDrag"></div>
        <!-- 本步响应（试跑后填充）：与「扫描URL」同款 查看（3.507 组件化）；
             响应文本里选中一段 → 右键「设为提取变量」 -->
        <div class="bfp-resp" v-if="curDryStep" ref="respRef" :style="respStyle">
          <div class="bfp-resp-head">
            {{ $t('Brute.Step.RespTitle', { n: activeStep + 1 }) }}
            <span class="bfp-resp-status" v-if="curDryStep.Status">{{ $t('Brute.Step.RespStatus', { s: curDryStep.Status }) }}</span>
            <span class="bfp-resp-err" v-if="curDryStep.Err">{{ curDryStep.Err }}</span>
            <span class="bfp-resp-stop" v-if="curDryStep.Stopped">{{ $t('Brute.Step.Aborted') }}</span>
          </div>
          <BrutePacketView
              class="bfp-resp-view"
              extractable
              :request="curDryStep.Request"
              :response="curDryStep.Response"
              @resp-select="onRespSel"
              @resp-extract="onRespExtract"
          >
            <!-- 2026-11-29：本步显式编码（非 Auto 时作为下发 BodyCharset，节点按它编码请求体；
                 响应体由节点按「响应头 charset → BodyCharset」解码后回传，改编码后重跑试跑生效） -->
            <template #status-extra>
              <span class="bpv-charset">
                {{ $t('common.charsetSideRequest') }}
                <CharsetBadge
                    :charset="curStep?.detectedCharset || ''"
                    :value="curStep?.packetCharset || 'Auto'"
                    editable
                    :title="$t('common.charsetTipRequest')"
                    @change="onStepCharsetPick"
                />
              </span>
            </template>
          </BrutePacketView>
          <div class="bfp-resp-extracts" v-if="extractList(curDryStep).length">
            <span v-for="e in extractList(curDryStep)" :key="e.k" class="bfp-resp-extract" :title="e.k">
              {{ e.k }} = {{ e.v || '∅' }}
            </span>
          </div>
        </div>
      </div>

      <!-- 右侧面板：执行 + 变量 + 提取器 -->
      <div class="bfp-vars">
        <div class="bfp-run">
          <div class="bfp-run-actions">
            <!-- 3.517 主按钮三态：立即执行 → 爆破中(暂停) → (已暂停)继续；
                 2026-10-31 气泡随模式切换；模式总开关 = ②「启用压力测试」（见 stressOn）；
                 2026-11-01 starting：启动流程（载荷构建/压测 Start 往返）期间置灰显示"启动中…"，
                 防止用户短时间重复点击重复开跑 -->
            <TipBubble :content="stressOn ? $t('Brute.Packet.StressModeTip') : $t('Brute.Packet.Tip.Run')">
              <button class="bfp-btn primary" :disabled="starting || (!running && !stressOn && !!planInfo.error)"
                      @click="onMainAction">
                <svg v-if="!running" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="vertical-align:-2px;">
                  <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/>
                </svg>
                <svg v-else-if="!paused" width="13" height="13" viewBox="0 0 24 24" fill="currentColor" stroke="none" style="vertical-align:-2px;">
                  <rect x="6" y="4" width="4" height="16" rx="1"/><rect x="14" y="4" width="4" height="16" rx="1"/>
                </svg>
                <svg v-else width="13" height="13" viewBox="0 0 24 24" fill="currentColor" stroke="none" style="vertical-align:-2px;">
                  <polygon points="7 4 20 12 7 20 7 4"/>
                </svg>
                {{ starting ? $t('Brute.Packet.Starting') : (!running ? (stressOn ? $t('Brute.Packet.RunStress') : $t('Brute.Packet.RunNow')) : (paused ? $t('Brute.Action.Resume') : $t('Brute.Action.Pause'))) }}
              </button>
            </TipBubble>
            <TipBubble :content="$t('Brute.Packet.Tip.Stop')">
              <button class="bfp-btn" :disabled="!running" @click="onStop">{{ $t('Brute.Payload.Action.Stop') }}</button>
            </TipBubble>
          </div>
          <!-- 2026-10-31（用户需求）：原「压力测试」模式开关已删除 —— 压测模式改由
               ②Payload 设置「启用压力测试」总开关（stress.Enabled）唯一控制；
               开启后「立即执行」不再发起爆破，而是用当前报文作请求模板发起压测任务，
               进度与最终报告在第⑤页签查看。 -->
          <div class="bfp-run-plan">
            {{ $t('Brute.Set.PlanTotal') }}<b>{{ planInfo.total.toLocaleString() }}</b>
            <span v-if="planInfo.error" class="bfp-run-err"> {{ $t('Brute.Status.PlanErr.' + planInfo.error) }}</span>
          </div>
        </div>

        <div class="bfp-vars-head">
          {{ $t('Brute.Packet.VarsTitle') }}
          <HintIcon :text="$t('Brute.Packet.VarsFoot')" />
          <span style="margin-left:auto;font-weight:400;color:var(--tss-fg-dim)">{{ variableNames.length }}</span>
        </div>
        <div class="bfp-vars-ops">
          <TipBubble :content="$t('Brute.Packet.Tip.AddVar')">
            <button class="bfp-btn" @click="addVariableAtCursor">{{ $t('Brute.Packet.Action.AddVar') }}</button>
          </TipBubble>
          <TipBubble :content="$t('Brute.Packet.Tip.ClearVars')">
            <button class="bfp-btn" :disabled="variableNames.length === 0" @click="onClearVars">{{ $t('Brute.Packet.Action.ClearVars') }}</button>
          </TipBubble>
        </div>
        <div class="bfp-vars-list">
          <div v-if="variableNames.length === 0" class="bfp-vars-empty">
            {{ $t('Brute.Packet.NoVar') }}
          </div>
          <div v-for="name in variableNames" :key="name" class="bfp-var-item">
            <input
                class="bfp-var-name"
                :value="name"
                @keydown.enter.prevent="commitRename(name, ($event.target as HTMLInputElement).value)"
                @blur="commitRename(name, ($event.target as HTMLInputElement).value)"
                @keydown.esc.prevent="($event.target as HTMLInputElement).value = name"
            />
            <span class="bfp-var-src" :class="{ unbound: !boundSourceName(name) }" :title="boundSourceName(name) || $t('Brute.Packet.Unbound')">
              {{ boundSourceName(name) || $t('Brute.Packet.Unbound') }}
            </span>
            <button class="bfp-var-del" :title="$t('Brute.Packet.Action.DelVar')" @click="emit('remove-variable', name)">×</button>
          </div>
        </div>

        <!-- 提取变量（3.506）：当前步骤的提取器，产出 §$步号.名字§ 供后续步骤引用；
             2026-10-31：用法长文本（原 bfp-vars-foot）并入标题旁气泡 -->
        <div class="bfp-vars-head">
          {{ $t('Brute.Extract.Title') }}
          <HintIcon :text="$t('Brute.Extract.Hint')" />
          <span style="margin-left:auto;font-weight:400;color:var(--tss-fg-dim)">{{ curStep?.extractors.length || 0 }}</span>
        </div>
        <div class="bfp-vars-list" v-if="curStep?.extractors.length">
          <div v-for="(ex, k) in curStep.extractors" :key="ex.id" class="bfp-ex-item">
            <input class="bfp-var-name" :value="ex.name"
                   @change="patchExtractor(k, { name: ($event.target as HTMLInputElement).value })" />
            <select class="bfp-ex-from" :value="ex.from" @change="patchExtractor(k, { from: ($event.target as HTMLSelectElement).value })">
              <option value="body">{{ $t('Brute.Extract.From.body') }}</option>
              <option value="headers">{{ $t('Brute.Extract.From.headers') }}</option>
              <option value="status">{{ $t('Brute.Extract.From.status') }}</option>
            </select>
            <input class="bfp-ex-regex" :value="ex.regex" :placeholder="$t('Brute.Ph.ExtractRegex')"
                   @change="patchExtractor(k, { regex: ($event.target as HTMLInputElement).value })" />
            <span class="bfp-ex-val" :title="extractorPreview(ex)">{{ extractorPreview(ex) || '∅' }}</span>
            <button class="bfp-var-del" @click="emit('remove-extractor', activeStep, ex.id)">×</button>
          </div>
        </div>
      </div>
    </div>

    <!-- 变量气泡预览（3.516）：hover 在 §变量§ 上显示取值来源与预览值 -->
    <div v-if="hoverTip.show" class="bfp-hover" :style="{ top: hoverTip.y + 'px', left: hoverTip.x + 'px' }">
      <div class="bfp-hover-name">{{ hoverTip.name }}</div>
      <div v-for="(l, i) in hoverTip.lines" :key="i" class="bfp-hover-line">
        <span v-if="l.k" class="bfp-hover-k">{{ l.k }}：</span>{{ l.v }}
      </div>
    </div>

    <!-- 报文编辑器右键菜单（3.516 换通用 BruteCtxMenu：多级子菜单，后续功能往 editorCtxItems 里挂；
         3.561 起 = 图标 + 文案 + 快捷键提示 + 分组分隔线）
         ★ 容器必须 `@mousedown.prevent`：否则点击菜单会先把焦点从 CodeMirror 移走、选区消失，
           「剪切 / 复制 / 删除」就作用不到用户刚选的内容 —— 这类故障不报错、只表现为"点了没反应"。 -->
    <div
        v-if="ctxMenu.show" ref="bfpCtxMenuEl" class="bfp-ctx" :style="{ top: ctxMenu.y + 'px', left: ctxMenu.x + 'px' }"
        @mousedown.prevent @click.stop v-ctx-fit
    >
      <BruteCtxMenu :items="editorCtxItems" @pick="onCtxPick" />
    </div>
    <!-- 响应区不再自带右键菜单（3.567）：它的「设为提取变量」已并入报文查看器的
         **标准编辑菜单**（useHttpEditor 的内置菜单 + extras），见 BrutePacketView.vue。 -->

  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted, watch, nextTick } from 'vue'
import TipDot from '@/components/common/TipDot.vue'
// 2026-10-31（用户需求）：全功能气泡提示 —— HintIcon=标签旁 ⓘ，TipBubble=整按钮/徽章悬停气泡
import HintIcon from '@/components/other/HintIcon.vue'
import TipBubble from '@/components/other/TipBubble.vue'
import { useI18n } from 'vue-i18n'
import { useHttpEditor } from '@/components/js/useHttpEditor'
import BrutePacketView from '@/components/subcomponent/BruteForce/BrutePacketView.vue'
import CharsetBadge from '@/components/common/CharsetBadge.vue'
import { wrapAsToken, toLf, parseTokens, parseFnToken, parseRequestTarget, parseHostPort, normalizeConnectHost } from '@/components/js/utils/bruteForce/bruteTemplate.ts'
import { splitLines, sourceSize } from '@/components/js/utils/bruteForce/brutePayload.ts'
import { responsePartsOf, buildAnchorRegex, extractFromResponse } from '@/components/js/utils/bruteForce/bruteChain.ts'
import { nextSample } from '@/components/js/utils/bruteForce/bruteSamples.ts'
import { isChainRefName, PAYLOAD_KINDS, PROCESS_KINDS, KIND_FNS, sourceToFnArgs, defaultProcessor, defaultSource, nextId } from '@/components/js/utils/bruteForce/bruteTypes.ts'
// 右键「发送到重放模块」（3.561）：与拦截面板/漏洞测试配置同一条渲染进程事件通道
import { eventBus } from '@/components/js/utils/eventBus.ts'
import { textToBase64, parseMethodFromRequest } from '@/components/js/utils/bruteSend.ts'
// 二进制步骤「发送到重放模块」要按**原始字节**走 base64（见 ctxSendToReplay 注释）
import { bytesToBase64 } from '@/components/js/utils/bruteForce/bruteTemplate.ts'
import { $alert } from '@/components/js/utils/alert'
import BruteCtxMenu from '@/components/subcomponent/BruteForce/BruteCtxMenu.vue'
import type { CtxMenuItem } from '@/components/subcomponent/BruteForce/BruteCtxMenu.vue'
// 3.567：「撤销 / 剪切 / 复制 / 粘贴 / 全选 / 删除」的命令实现全应用唯一一份（见其文件头）。
import { editUndo, editCut, editCopy, editPaste, editSelectAll, editDelete, preparePacketContextMenu } from '@/components/js/utils/httpEditMenu.ts'
// 报文框右键「编码/解码」二级菜单（算法与「编码解码」模块同源；Ctrl+Z 可撤销）
import { buildCodecCtxItems, clampFloatMenuInViewport } from '@/components/js/utils/packetCodecMenu.ts'
// 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供）：与重放模块同口径
import { formatPacketJsonText } from '@/components/js/utils/packetJsonFormat'
import type { BruteStep, AttackMode, BruteSettings, PayloadKind, PayloadProcessKind, PayloadSource } from '@/components/js/utils/bruteForce/bruteTypes.ts'
import type { HttpBruteDryRunStepWire } from '@/components/js/utils/bruteForce/bruteTypes.ts'
import type { StressConf } from '@/components/js/utils/stress/stressTypes.ts'

const props = defineProps<{
  /** 当前步骤的模板文本（v-model；编辑器只编辑当前步骤） */
  templateText: string
  /** 全部步骤（渲染步骤条 / 提取器面板用；修改走 emit，主模块持有事实源） */
  steps: BruteStep[]
  /** 当前步骤下标 */
  activeStep: number
  /** 全部变量名（各步骤并集，主模块算好传入） */
  variableNames: string[]
  bindings: Record<string, string>
  sources: PayloadSource[]
  /** 该页签当前是否可见（v-show 常驻挂载；变为可见时要 refresh CodeMirror） */
  active: boolean
  /** 扫描节点列表（右侧面板"选择扫描节点"用） */
  nodeArr: any[]
  /** 运行设置（节点 / 分隔符 / 同一字典的载荷源；直接改这个响应式对象的字段） */
  settings: BruteSettings
  /** 压力测试参数（主模块持有事实源，这里只读 Enabled）：「启用压力测试」开 → 「立即执行」发起压测 */
  stress: StressConf
  attackMode: AttackMode
  running: boolean
  /** 启动流程进行中（载荷构建/压测 Start 往返；主按钮置灰防重复点击，2026-11-01） */
  starting: boolean
  /** 已暂停（3.517：主按钮据此切换 暂停/继续 文案） */
  paused: boolean
  /** 试跑进行中 */
  dryRunning: boolean
  /** 试跑结果（按步骤下标；once 步骤也在内） */
  dryRunSteps: HttpBruteDryRunStepWire[]
  planInfo: { varNames: string[]; sizes: number[]; total: number; error: string; max: number }
  /**
   * 取某步骤的**待发字节**（2026-10-09）。
   * 原始字节由主模块的旁路表持有（不进响应式系统），本组件只通过这个函数句柄取；
   * 文本步骤返回 `toCrlf(template)` 的 UTF-8 字节，二进制步骤返回"原始字节 + 行级改动"
   * 的重建结果（见 reconstructPacketBytes）——「发送到重放模块」用它保证字节无损。
   */
  stepBytes: (idx: number) => Uint8Array
}>()

const emit = defineEmits<{
  (e: 'update:templateText', v: string): void
  (e: 'update:attackMode', v: AttackMode): void
  (e: 'update:activeStep', v: number): void
  (e: 'rename-variable', oldName: string, newName: string): void
  (e: 'remove-variable', name: string): void
  (e: 'clear-variables'): void
  (e: 'add-step'): void
  (e: 'remove-step', idx: number): void
  (e: 'patch-step', idx: number, patch: Partial<BruteStep>): void
  (e: 'add-extractor', stepIdx: number, ex: { name: string; from: string; regex: string; group: number }): void
  (e: 'remove-extractor', stepIdx: number, id: string): void
  (e: 'patch-extractor', stepIdx: number, id: string, patch: Record<string, any>): void
  (e: 'dry-run'): void
  (e: 'start'): void
  (e: 'stop'): void
  (e: 'pause-toggle'): void
  /** 右键「新建载荷源」：把新建的默认参数载荷源收进主模块事实源（随后在 ②Payload 设置里编辑） */
  (e: 'add-source', src: PayloadSource): void
  /** 右键「设为载荷源 / Payload 处理」：变量 → 载荷源 绑定（覆盖式；②里同样可改，双向联动） */
  (e: 'bind-source', name: string, sourceId: string): void
  /** 右键「Payload 处理」：给载荷源的处理链**尾部**追加一条默认规则 */
  (e: 'append-processor', sourceId: string, kind: PayloadProcessKind): void
}>()

const { t } = useI18n()

const editorRef = ref<HTMLTextAreaElement | null>(null)
const selectionLen = ref(0)
let editorApi: any = null
let editor: any = null
/** 由外部（props 变化 / 代码设置）写入编辑器时抑制 change 回传，避免循环 */
let syncing = false
/**
 * 最后一次**非空**选区（位置 + 文本）。
 * 为什么必须记：点「设为变量」时浏览器先把焦点从编辑器移到按钮，CodeMirror 的
 * `getSelection()` 此时已经空了（真机实测：选中 admin 后点按钮毫无反应），
 * 必须在 cursorActivity 里把选区记下来，点击时用记下的位置做替换。
 */
let lastSel: { from: any; to: any; text: string } | null = null

const curStep = computed(() => props.steps[props.activeStep])
/** 当前步骤的试跑记录（Index 与步骤下标对应；未试跑为 undefined） */
const curDryStep = computed(() => props.dryRunSteps.find((s) => s.Index === props.activeStep))

/** 步骤显式编码（2026-11-29）：写回步骤 packetCharset，走既有 patch-step 链路随模板下发 */
function onStepCharsetPick(v: string): void {
  emit('patch-step', props.activeStep, { packetCharset: v || 'Auto' })
}

const variableNames = computed(() => props.variableNames)

function boundSourceName(name: string): string {
  const id = props.bindings[name]
  const src = props.sources.find((s) => s.id === id)
  if (src) return src.id
  return props.sources[0] ? props.sources[0].id : ''
}

// ───────────────────────── 步骤切换 ─────────────────────────

function switchStep(i: number) {
  if (i === props.activeStep) return
  // 当前内容已随编辑实时同步（update:templateText），直接换下标
  emit('update:activeStep', i)
}

// ───────────────────────── 变量覆盖高亮（CodeMirror overlay） ─────────────────────────

/** 实时扫描 `§名字§` 着色：overlay 在每次内容变化后由 CodeMirror 自动重跑 */
function varOverlay() {
  return {
    token(stream: any) {
      const m = String(stream.string).slice(stream.pos).match(/^§[^§\r\n]{1,200}§/)
      if (m) {
        stream.pos += m[0].length
        return 'bf-var-token'
      }
      // 落单的 §（用户只打了一半）标红，便于发现写坏的 token
      if (stream.string[stream.pos] === '§') {
        stream.pos += 1
        return 'bf-var-token-invalid'
      }
      stream.next()
      return null
    },
  }
}

// ───────────────────────── 编辑器与外部文本同步 ─────────────────────────

function syncEditorFromProp() {
  if (!editor) return
  const want = toLf(props.templateText || '')
  if (editor.getValue() === want) return
  syncing = true
  editorApi?.setValue(want)
  nextTick(() => { syncing = false })
}

watch(() => props.templateText, syncEditorFromProp)
// 切步骤时同步加载新步骤的模板
watch(() => props.activeStep, () => { lastSel = null; selectionLen.value = 0; syncEditorFromProp() })

onMounted(async () => {
  if (!editorRef.value) return
  // 注意：useHttpEditor 收的是 **ref 对象**（内部用 textareaRef.value 取 DOM），
  // 传元素本身会让 createEditor 直接返回（真机上表现为"编辑器没出来"）。
  // 3.567：关掉 useHttpEditor 的**内置**编辑菜单 —— 本页签有自己更丰富的领域菜单，
  // 编辑类动作通过下面 ctx* 直接复用 `js/utils/httpEditMenu.ts` 的**同一批命令**（不是复制一份）。
  editorApi = useHttpEditor(editorRef as any, { theme: 'default', editMenu: false })
  await editorApi.createEditor()
  editor = editorApi.getEditor()
  if (!editor) {
    console.warn('[BruteForce] 报文编辑器初始化失败')
    return
  }
  editor.addOverlay(varOverlay())
  editor.on('change', () => {
    if (syncing) return
    emit('update:templateText', editor.getValue())
  })
  // 全选后粘贴整包 = 新报文首次进入编辑器：连接地址标签重新初始化一次（2026-12-03，
  // 与重放模块同口径）。判定必须在粘贴**前**做（change 时选区已被替换掉）。
  editor.on('paste', (cm: any, e: ClipboardEvent) => {
    if (syncing) return
    const from = cm.indexFromPos(cm.getCursor('from'))
    const to = cm.indexFromPos(cm.getCursor('to'))
    const fullReplace = from === 0 && to >= (cm.getValue() || '').length
    if (!fullReplace) return
    if (!e.clipboardData?.getData('text')?.trim()) return
    nextTick(() => reinitHostTagFromTemplate(cm.getValue()))
  })
  const updateSel = () => {
    const sel = editor.getSelection() || ''
    if (sel) lastSel = { from: editor.getCursor('from'), to: editor.getCursor('to'), text: sel }
    selectionLen.value = sel.length
  }
  editor.on('cursorActivity', updateSel)
  editor.on('focus', updateSel)
  // 气泡预览（3.516）：编辑器内部滚动时气泡定位会失效，直接隐藏
  editor.on('scroll', hideHoverTip)
  // 刻意不在 blur 时清零：用户"选中 → 点按钮"必然先 blur，清零会让按钮在点击瞬间变灰
  syncEditorFromProp()
})

// 页签被切成可见（本模块用 v-show 常驻挂载，创建时可能整块是隐藏的）后必须刷新，
// 否则 CodeMirror 量不到尺寸 → 只显示一条细缝。
watch(() => props.active, (on) => {
  if (!on) return
  nextTick(() => {
    const cm = editorApi?.getEditor?.()
    if (cm) { cm.refresh(); cm.focus?.() }
  })
})

onUnmounted(() => {
  try { editorApi?.destroyEditor?.() } catch { /* 忽略重复销毁 */ }
  if (hoverTimer) { clearTimeout(hoverTimer); hoverTimer = 0 }
  editor = null
  editorApi = null
})

// ───────────────────────── 变量气泡预览（3.516，hover 在 §变量§ 上显示取值来源与预览） ─────────────────────────

const hoverTip = reactive<{ show: boolean; x: number; y: number; name: string; lines: Array<{ k: string; v: string }> }>({
  show: false, x: 0, y: 0, name: '', lines: [],
})
let hoverTimer: any = 0

/** 编辑器 mousemove：定位鼠标下的 token，命中 §变量§ 时组装预览行（60ms 节流） */
function onEditorHover(e: MouseEvent) {
  if (!editor) return
  if (hoverTimer) clearTimeout(hoverTimer)
  hoverTimer = window.setTimeout(() => {
    hoverTimer = 0
    try {
      const pos = editor.coordsChar({ left: e.clientX, top: e.clientY }, 'window')
      const lineText = editor.getLine(pos.line) || ''
      let name = ''
      for (const t of parseTokens(lineText)) {
        if (pos.ch >= t.start && pos.ch < t.end) { name = t.base; break }
      }
      if (!name) { hoverTip.show = false; return }
      const lines = tokenPreviewLines(name)
      if (!lines.length) { hoverTip.show = false; return }
      hoverTip.name = name
      hoverTip.lines = lines
      hoverTip.x = Math.min(e.clientX + 14, window.innerWidth - 380)
      hoverTip.y = Math.min(e.clientY + 18, window.innerHeight - 130)
      hoverTip.show = true
    } catch { hoverTip.show = false }
  }, 60)
}

function hideHoverTip() {
  if (hoverTimer) { clearTimeout(hoverTimer); hoverTimer = 0 }
  hoverTip.show = false
}

/** 组装气泡内容：提取引用 §$N.名§ 显示来源步骤/来源/正则/试跑值；载荷变量显示绑定源/行数/首条值 */
function tokenPreviewLines(name: string): Array<{ k: string; v: string }> {
  const out: Array<{ k: string; v: string }> = []
  if (isChainRefName(name)) {
    const dot = name.indexOf('.')
    const stepIdx = Number(name.slice(1, dot))
    const exName = name.slice(dot + 1)
    const ex = props.steps[stepIdx]?.extractors.find((x) => x.name === exName)
    if (!ex) return out
    const fromText = ex.from === 'headers' ? t('Brute.Extract.From.headers') : ex.from === 'status' ? t('Brute.Extract.From.status') : t('Brute.Extract.From.body')
    out.push({ k: '', v: t('Brute.Packet.Hover.Extract', { n: stepIdx + 1, from: fromText }) })
    if (ex.regex) {
      const re = ex.regex.length > 60 ? ex.regex.slice(0, 59) + '…' : ex.regex
      out.push({ k: t('Brute.Packet.Hover.RegexK'), v: re })
    }
    const val = props.dryRunSteps.find((s) => s.Index === stepIdx)?.Extracts?.[name] || ''
    out.push({ k: t('Brute.Packet.Hover.ValueK'), v: val ? (val.length > 60 ? val.slice(0, 59) + '…' : val) : t('Brute.Packet.Hover.NoRun') })
    return out
  }
  const id = props.bindings[name]
  const src = props.sources.find((s) => s.id === id) || props.sources[0]
  if (!src) return out
  // kind 文案先落局部变量：纯展示插值（i18n 护栏禁止 `kind: t(` 的直写形态，避免与数据字段混淆）
  const kindText = t('Brute.Kind.' + src.kind)
  out.push({ k: '', v: t('Brute.Packet.Hover.Source', { src: src.id, kind: kindText, rows: sourceSize(src).toLocaleString() }) })
  // 处理链条数（3.530）：右键「Payload 处理」追加的规则在此可见；参数在 ②Payload 设置里编辑
  if (src.process.length) {
    out.push({ k: '', v: t('Brute.Packet.Hover.ProcN', { n: src.process.length }) })
  }
  if (src.kind === 'list' || src.kind === 'file') {
    const text = src.kind === 'list' ? src.listText : src.fileText
    const first = splitLines(text)[0] || ''
    if (first) out.push({ k: t('Brute.Packet.Hover.FirstK'), v: first.length > 60 ? first.slice(0, 59) + '…' : first })
  }
  return out
}

// ───────────────────────── 变量操作 ─────────────────────────

/**
 * 把当前选中的文本原地变成变量 token，返回变量名（2026-10-06，3.498 用户需求）。
 * 选中 abc → 原地变成 §abc§，选中的内容本身就是变量名——所见即变量，
 * 同一文本在报文其他位置再次选中设置时自动归并为同一变量（同名 token 同一 payload）。
 * 无选区/清洗后为空返回 ''（不改动报文）。3.530 起右键「设为载荷源 / Payload 处理」复用。
 */
function selectionAsToken(): string {
  if (!editor) return ''
  const live = editor.getSelection() || ''
  let from: any = null
  let to: any = null
  let text = live
  if (live) {
    from = editor.getCursor('from')
    to = editor.getCursor('to')
  } else if (lastSel) {
    // 焦点已移走（点击按钮导致 blur）——用记下的选区位置替换，等效于用户选中后点按钮
    from = lastSel.from
    to = lastSel.to
    text = lastSel.text
  } else {
    return ''
  }
  // 变量名清洗：变量 token 不允许 § 与换行（与 TOKEN_RE / renameVariable 同一口径）；
  // 清洗后为空（选区全是空白/§/换行）则不操作；TOKEN_RE 上限 64 字符，超长截断
  // （否则高亮与解析都会静默失效）
  const clean = String(text || '').replace(/[§\r\n]/g, '').trim()
  if (!clean || !from) return ''
  // 3.518：「设为变量」= **本步骤独立**变量（内部名 S{n}.名字，S1 = 步骤 1）——
  // 两个步骤各自设同名变量时互不相干、可绑定不同载荷；点 × 删除也只影响本步骤。
  // 跨步骤共享同一载荷的变量走「添加变量」（无前缀的 §名字§，旧语义不变）。
  const scoped = 'S' + (props.activeStep + 1) + '.' + clean.slice(0, 58)
  editor.replaceRange(wrapAsToken(scoped), from, to, 'bf-setvar')
  lastSel = null
  selectionLen.value = 0
  editor.focus()
  return scoped
}

function setSelectionAsVariable() { selectionAsToken() }

/**
 * 取函数式 token 的 **base**（变量键，3.531）：有选区/lastSel = `S{n}.` + 清洗文本；
 * 无选区 = `S{n}.vN` 自动名（避开现有变量）。**不改报文** —— 报文由调用方写入完整函数式 token。
 */
function ensureTokenBase(): string {
  const live = editor?.getSelection() || ''
  const text = live || lastSel?.text || ''
  if (text) {
    const clean = String(text).replace(/[§\r\n]/g, '').trim().slice(0, 58)
    if (!clean) return ''
    return 'S' + (props.activeStep + 1) + '.' + clean
  }
  const used = new Set(props.variableNames)
  let i = 1
  while (used.has('v' + i)) i++
  return 'S' + (props.activeStep + 1) + '.v' + i
}

/** 载荷源 → 函数式 token 名 `base.fn(args)`（args 解析失败时退化为普通 base） */
function inlineTokenName(base: string, src: PayloadSource): string {
  const fn = KIND_FNS[src.kind]
  const args = fn !== undefined ? sourceToFnArgs(src) : null
  if (fn === undefined || args === null) return base
  return base + '.' + fn + '(' + args + ')'
}

/** 用完整 token 文本替换当前选区（无选区时插到光标处） */
function replaceSelectionWithToken(base: string, src: PayloadSource): boolean {
  if (!editor) return false
  const text = '§' + inlineTokenName(base, src) + '§'
  const live = editor.getSelection() || ''
  if (live) {
    editor.replaceRange(text, editor.getCursor('from'), editor.getCursor('to'), 'bf-setvar')
  } else if (lastSel) {
    editor.replaceRange(text, lastSel.from, lastSel.to, 'bf-setvar')
  } else {
    editor.replaceRange(text, editor.getCursor(), null, 'bf-setvar')
  }
  lastSel = null
  selectionLen.value = 0
  editor.focus()
  return true
}

/**
 * 新建一个**函数式专属载荷源**（3.531）：kind/参数即 token 的镜像（fromToken = base）。
 * 3.542：右键菜单只按类型新建（"克隆某个已有源"的入口已撤），故不再接受 fromSrc。
 */
function makeOwnSource(base: string, kind: PayloadKind): PayloadSource {
  const id = 'P' + (props.sources.length + 1) + '_' + nextId('').slice(-3)
  const own = defaultSource(kind, id)
  own.fromToken = base
  return own
}

/** 右键「设为载荷源」（3.531 函数式）：建默认参数专属源 → 函数式 token（如 §S1.v1.int(1,100,1,0)§） */
function createSourceAndBind(kind: PayloadKind) {
  const base = ensureTokenBase()
  if (!base) return
  const own = makeOwnSource(base, kind)
  emit('add-source', own)
  emit('bind-source', base, own.id)
  replaceSelectionWithToken(base, own)
}

/**
 * 右键「Payload 处理」（3.533 简化）：给选中变量绑定源的**处理链尾部**追加一条规则 ——
 * 处理链不再内联进报文（管道段方案撤回，用户反馈不直观），唯一事实源是 ②Payload 设置的
 * process[]；追加后主模块在底部状态条提示，到 ②里调整顺序/参数。
 * 纯文本选区先转成变量 token（§S1.名§）再追加；提取引用（§$N.名§）不处理。
 */
function applyProcessorToSelection(kind: PayloadProcessKind) {
  let name = tokenNameAtSelection()
  if (!name) name = selectionAsToken()      // 选区是纯文本：先转成变量 token
  if (!name || isChainRefName(name)) return // 提取引用（§$N.名§）不是载荷变量
  const bound = props.bindings[name] || props.sources[0]?.id || ''
  if (!bound) return
  if (!props.bindings[name]) emit('bind-source', name, bound)
  emit('append-processor', bound, kind)
}

/**
 * 定位右键目标的**载荷变量键**（3.530/3.531，给「Payload 处理」用；函数式 token 取 base）：
 * 选区文本本身是完整 §名§ token → 直接取；否则看记下的选区，再扫光标所在行找覆盖光标的
 * token（含光标贴着 token 右侧）。返回 '' = 无目标（有非 token 选区时由动作先转 token）。
 */
function tokenNameAtSelection(): string {
  if (!editor) return ''
  const live = editor.getSelection() || ''
  const selText = live || lastSel?.text || ''
  const m = /^§([^§\r\n]{1,200})§$/.exec(selText)
  if (live || lastSel) {
    if (m) return parseFnToken(m[1])?.base ?? m[1]
    if (live) return ''   // 有实时选区但不是完整 token → 交给动作先转 token
  }
  const cur = editor.getCursor()
  const lineText = editor.getLine(cur.line) || ''
  for (const t of parseTokens(lineText)) {
    if (cur.ch >= t.start && cur.ch <= t.end) return t.base
  }
  return ''
}

/**
 * 「添加变量」：有选区时同「设为变量」（选中文本即变量名）；
 * 无选区时在光标处插入空的 §§ 并把光标放到两个 § 之间，用户直接输入变量名。
 */
function addVariableAtCursor() {
  if (!editor) return
  if (editor.getSelection() || lastSel) {
    setSelectionAsVariable()
    return
  }
  // 记住插入点：replaceRange 后光标定位 to = 插入起点 + 1（跳过第一个 §，落在两个 § 之间）
  const at = editor.getCursor()
  editor.replaceRange('§§', at, null, 'bf-addvar')
  editor.setCursor({ line: at.line, ch: at.ch + 1 })
  editor.focus()
}

function commitRename(oldName: string, newName: string) {
  const clean = String(newName || '').replace(/[§\r\n]/g, '').trim()
  if (!clean || clean === oldName) return
  emit('rename-variable', oldName, clean)
}

// ───────────────────────── Host 域名标签（3.523：双击编辑域名+端口；
//                 2026-12-03 语义改为「真实连接地址」，与重放 replay-host-tag 同款） ─────────────────────────

const hostEdit = ref(false)
const hostDraft = ref('')
const hostInputRef = ref<HTMLInputElement | null>(null)

/**
 * 标签显示文本 = 本步骤「真实连接地址」（host[:port]，默认端口省略）。
 * 专门用于 Host 头篡改类漏洞验证：报文 Host 头与实际 TCP 连接地址允许不同 ——
 * 步骤 targetHost 覆写非空时显示它（双击编辑也只写它，**不写回报文**）；
 * 未覆写（旧配置/手工新步骤）回退按模板解析（旧行为兜底）。
 */
const hostTag = computed(() => {
  const override = normalizeConnectHost(curStep.value?.targetHost || '')
  if (override) return override
  const t = parseRequestTarget(props.templateText || '', !!props.steps[props.activeStep]?.isHttps)
  if (!t.host) return '—'
  return t.explicitPort ? `${t.host}:${t.port}` : t.host
})

function beginHostEdit() {
  hostDraft.value = hostTag.value === '—' ? '' : hostTag.value
  hostEdit.value = true
  nextTick(() => { hostInputRef.value?.focus(); hostInputRef.value?.select() })
}

function cancelHostEdit() { hostEdit.value = false }

/** 确认编辑：只写本步骤的「真实连接地址」覆写（targetHost），报文模板一个字都不动 ——
 *  发送/下发时 TCP 连这里，报文 Host 头原样发出（Host 头篡改验证的前提）。 */
function commitHostEdit() {
  if (!hostEdit.value) return
  hostEdit.value = false
  const parsed = parseHostPort(hostDraft.value)
  if (!parsed) return
  const defaultPort = !!props.steps[props.activeStep]?.isHttps ? 443 : 80
  const display = parsed.port && parsed.port !== defaultPort ? `${parsed.host}:${parsed.port}` : parsed.host
  emit('patch-step', props.activeStep, { targetHost: display })
}

/**
 * 全选后粘贴整包（或载入示例）= 新报文首次进入编辑器：连接地址按新报文重新初始化一次
 * （2026-12-03 用户需求，与重放模块同口径）；之后的局部编辑不再联动。
 */
function reinitHostTagFromTemplate(text: string): void {
  const t = parseRequestTarget(text || '', !!props.steps[props.activeStep]?.isHttps)
  const display = t.host ? (t.explicitPort ? `${t.host}:${t.port}` : t.host) : ''
  emit('patch-step', props.activeStep, { targetHost: display || undefined })
}

// 模板里直接写 emit('x') 会被 i18n 护栏误判为裸 t('...') 调用，统一用包装函数转发
function onStart() { emit('start') }
/** 主按钮三态（3.517）：未运行 = 立即执行；运行中 = 暂停/继续（节点模式下发 httpBrute-pause）。
 *  starting（2026-11-01）：启动流程进行中直接忽略点击（按钮已置灰，这里兜键盘/程序触发） */
function onMainAction() {
  if (props.starting) return
  if (!props.running) { onStart(); return }
  emit('pause-toggle')
}
function onStop() { emit('stop') }
/** 清空变量：跨全部步骤还原（emit 给主模块遍历处理） */
function onClearVars() { emit('clear-variables') }

/** 切换爆破模式（行行对齐 / 交叉 / 使用同一字典 / 按分隔符拆分） */
function onModeChange(e: Event) {
  emit('update:attackMode', (e.target as HTMLSelectElement).value as AttackMode)
}

/**
 * 示例循环游标（每点一次换下一种格式，2026-10-08 用户需求）。
 * 放在 setup 里而不是组件状态：本页签用 `v-show` 常驻挂载，会话内不会重建，累加即可；
 * 也不需要响应式（没人渲染它）。
 */
let sampleIdx = 0

/**
 * 载入示例报文（新用户不知道格式时可直接看；也可当作最小可用起点）。
 * **每点一次换一种**：表单提交 → JSON → 文件上传 → 查询串 → XML，点满一圈回到第一个。
 * 样例文本（含 Content-Length 的自动计算）在 `bruteForce/bruteSamples.ts`，那里有单测钉住。
 */
function loadSample() {
  if (!editor) return
  const picked = nextSample(sampleIdx)
  sampleIdx = picked.index
  syncing = true
  editorApi.setValue(picked.text)
  emit('update:templateText', picked.text)
  // 载入示例 = 新报文进入编辑器：连接地址标签初始化一次（2026-12-03）
  reinitHostTagFromTemplate(picked.text)
  nextTick(() => { syncing = false })
}

// ───────────────────────── 试跑响应区上下分割条（3.529） ─────────────────────────

/**
 * 试跑响应区高度（px）：≥0 = 拖过的固定高度（**0 = 被拖到收起**，同样记忆；
 * 解除 max-height 自适应）；-1 = 从未拖过，维持原有自适应（max-height 44%）。
 * 持久化到 localStorage。
 */
const respHeight = ref<number>((() => {
  try {
    const raw = localStorage.getItem('brute.respH')
    if (raw !== null && Number(raw) >= 0) return Number(raw)
  } catch { /* 忽略 */ }
  return -1
})())
const respRef = ref<HTMLElement | null>(null)
const respStyle = computed(() => respHeight.value >= 0
  ? { height: respHeight.value + 'px', flex: 'none', maxHeight: 'none' }
  : {})

/** 拖动中 rAF 合并刷新请求编辑器排版（容器高度变化时 CodeMirror 必须重排版） */
let respDragRaf = 0
function scheduleEditorRefresh() {
  if (respDragRaf) return
  respDragRaf = requestAnimationFrame(() => {
    respDragRaf = 0
    try { editorApi?.updateHeight() } catch { /* 忽略 */ }
  })
}

/** 请求内容 ↔ 试跑响应 的分割条拖动：响应区**无最小限制**（可拖到 0 收起），编辑器保留 120px */
function startRespDrag(event: MouseEvent): void {
  const wrap = (event.target as HTMLElement).parentElement as HTMLElement | null
  if (!wrap) return
  const startY = event.clientY
  const startH = respHeight.value >= 0
    ? respHeight.value
    : (respRef.value?.getBoundingClientRect().height || 200)
  const maxH = Math.max(120, wrap.clientHeight - 120)

  function onMove(e: MouseEvent): void {
    // 向上拖（dy<0）= 响应区变高；下限 0（3.529 用户要求不设最小限制，拖没了可用分割条再拖回）
    respHeight.value = Math.max(0, Math.min(maxH, startH - (e.clientY - startY)))
    try { localStorage.setItem('brute.respH', String(respHeight.value)) } catch { /* 忽略 */ }
    scheduleEditorRefresh()
  }
  function onUp(): void {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup', onUp)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    scheduleEditorRefresh()
  }
  document.body.style.cursor = 'ns-resize'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup', onUp)
}

// ───────────────────────── 试跑响应：选中即提取（3.506） ─────────────────────────

/** 响应查看器最后一次的非空选区（[start, end)，响应全文坐标；由 BrutePacketView 上报） */
let respSel: { start: number; end: number; text: string } | null = null

function onRespSel(sel: { start: number; end: number; text: string } | null) {
  respSel = sel
}

/**
 * 「设为提取变量」（3.567：菜单并入报文查看器的标准编辑菜单）：
 * 对选中文本生成上下文锚定正则，加到当前步骤的提取器里。
 */
function onRespExtract(sel: { start: number; end: number; text: string } | null) {
  respSel = sel
  if (!sel || !curDryStep.value) return
  const built = buildAnchorRegex(curDryStep.value.Response, sel.start, sel.end)
  if (!built.regex) return
  // 默认名字：ex1 / ex2 …（本步骤内不重复即可，主模块负责去重）
  const existing = curStep.value?.extractors.map((x) => x.name) || []
  let i = 1
  while (existing.includes('ex' + i)) i++
  emit('add-extractor', props.activeStep, {
    name: 'ex' + i,
    from: 'body',
    regex: built.regex,
    group: built.group,
  })
}

/**
 * 试跑记录里的提取结果展示（键值对列表）。
 * 只展示**当前仍存在**的提取器（按步骤配置算出 `$步号.名字` 再去试跑快照里取值）——
 * 删除/改名提取器后立即从展示里消失，而不是等下次试跑才刷新（试跑记录是上一次的快照）。
 */
function extractList(step: HttpBruteDryRunStepWire): Array<{ k: string; v: string }> {
  const obj = step.Extracts || {}
  const out: Array<{ k: string; v: string }> = []
  for (const ex of props.steps[step.Index]?.extractors || []) {
    const k = '$' + step.Index + '.' + ex.name
    if (k in obj) out.push({ k, v: obj[k] })
  }
  return out
}

/** 提取器的即时预览值（对当前试跑响应跑一遍；未试跑/提取不到显示空） */
function extractorPreview(ex: { from: string; regex: string; group: number }): string {
  if (!curDryStep.value) return ''
  const parts = responsePartsOf(curDryStep.value.Response)
  return extractFromResponse(parts, { from: ex.from as any, regex: ex.regex, group: ex.group })
}

// ───────────────────────── 编辑器右键菜单（3.516 建立；3.561 补齐编辑类动作） ─────────────────────────

const ctxMenu = reactive({ show: false, x: 0, y: 0, canSetVar: false, canProc: false, canUndo: false })

/**
 * 打开右键菜单。
 * 右键那一刻的实时选区/撤销栈决定各项可用性（菜单打开期间不会再变）：
 *   · canSetVar —— 有选区才可「设为变量 / 剪切」；
 *   · canProc   —— 有选区（可先转 token）或光标停在/贴着某个 §变量§ token 上才可「Payload 处理」；
 *   · canUndo   —— CodeMirror 撤销栈非空（清空数据包等也会进栈，故清空后仍可撤销）。
 * 无选区时把光标移到右键位置（与拦截面板一致）：否则「粘贴 / 删除」会作用在上一次的旧光标处。
 * 有选区时**不移动**光标 —— `setCursor` 会塌陷选区，等于把用户刚选的内容弄丢。
 */
function openCtxMenu(e: MouseEvent) {
  ctxMenu.canSetVar = !!(editor && (editor.getSelection() || ''))
  // 「Payload 处理」（3.530）：有选区（可先转 token）或光标停在/贴着某个 §变量§ token 上才可用
  ctxMenu.canProc = ctxMenu.canSetVar || !!tokenNameAtSelection()
  ctxMenu.canUndo = !!editor && (editor.historySize?.().undo || 0) > 0
  // 统一走共享 helper（全 GUI 报文框同一口径，2026-12-17）：有选区保留、无选区才定位光标。
  preparePacketContextMenu(editor, e)
  // fixed 定位 + 视口内收口，避免菜单贴边溢出（菜单已加高：图标 + 6 条分隔线）
  ctxMenu.x = Math.min(e.clientX, window.innerWidth - 210)
  ctxMenu.y = Math.min(e.clientY, window.innerHeight - 470)
  ctxMenu.show = true
}

/**
 * 点击其它区域时关闭右键菜单（根元素捕获阶段）。
 * 3.520 修复「插入变量」二级菜单点击无效果：菜单**内部**的点击必须放行 —— 此前捕获阶段
 * 无条件关菜单，Chromium 在事件监听器之间执行微任务检查点，Vue 当场卸载菜单 DOM，
 * click 还没到达菜单项菜单就没了（表现：点二级菜单毫无反应、响应菜单「设为提取变量」同样失效）。
 * 菜单内点击由 onCtxPick / onCtxExtract 自行关闭后执行动作。
 */
function closeCtxMenu(e?: MouseEvent) {
  if (e) {
    const t = e.target as HTMLElement | null
    if (t && t.closest && t.closest('.bfp-ctx')) return
  }
  if (ctxMenu.show) ctxMenu.show = false
}

/** Esc 关右键菜单：仅在菜单打开时拦截，避免影响 CodeMirror 自身的 Esc 语义 */
function onRootEsc(e: KeyboardEvent) {
  if (!ctxMenu.show) return
  e.preventDefault()
  closeCtxMenu()
}

// ───────────────────────── 右键菜单：编辑类动作（3.561） ─────────────────────────

// ─────────── 右键菜单：编辑类动作（3.561 建立；3.567 起**委托**给全应用唯一一份实现） ───────────
//
// 3.567：命令实现统一到 `js/utils/httpEditMenu.ts` —— 这样"点菜单"与"按 Ctrl+Z / Ctrl+X /
// Ctrl+C / Ctrl+V / Ctrl+A / Delete"是同一条代码路径（本工作区反复强调的"菜单项与快捷键同源"）。
// 本文件只保留"报文口径"相关的薄封装（CRLF 复制、canUndo 判据）。

/** 当前报文（**CRLF 口径**，用于「发送到重放模块」）。 */
function ctxPacketText(): string {
  return toLf(editor?.getValue() || '').replace(/\n/g, '\r\n')
}

/** 撤销：CodeMirror 原生撤销栈（与 Ctrl+Z 同一条命令） */
function ctxUndo() {
  if (!ctxMenu.canUndo) return
  editUndo(editor)
}

/** 复制：有选区复制选区，无选区复制**整份报文**（CRLF 口径 —— 见 httpEditMenu.editCopy 说明） */
async function ctxCopy(): Promise<void> {
  if (!(await editCopy(editor, { wholeAsCrlf: true }))) {
    $alert.error(t('common.error'), t('common.copyFailed'))
  }
}

/** 剪切：仅在有选区时可用（"整包剪切"没有意义，那是「清空数据包」） */
async function ctxCut(): Promise<void> {
  if (!(await editCut(editor))) $alert.error(t('common.error'), t('common.copyFailed'))
}

/** 粘贴：读剪贴板 → **先 LF 归一化**再插入（详见 httpEditMenu 文件头 ②） */
async function ctxPaste(): Promise<void> {
  if (!(await editPaste(editor))) $alert.error(t('common.error'), t('common.pasteFailed'))
}

/** 删除：CodeMirror 的 `delCharAfter`（与 Delete 键同一条命令） */
function ctxDelete() {
  editDelete(editor)
}

/** 全选：CodeMirror 的 `selectAll`（与 Ctrl+A 同一条命令） */
function ctxSelectAll() {
  editSelectAll(editor)
}

/**
 * 清空数据包：抹掉本步骤报文全文（**只清报文，不清变量之外的其它状态**）。
 * 用 `replaceRange(全文)` 而不是 `setValue('')`：后者会 `clearHistory()` 把撤销栈清零，
 * 而"清空"属于可后悔操作 —— 让紧跟其后的「撤销」还能把报文找回来。
 */
function ctxClearPacket() {
  if (!editor) return
  const last = editor.lastLine()
  const end = { line: last, ch: (editor.getLine(last) || '').length }
  if (last === 0 && end.ch === 0) return // 已是空报文
  editor.replaceRange('', { line: 0, ch: 0 }, end, 'bf-clearpacket')
  lastSel = null
  selectionLen.value = 0
  editor.focus()
}

/**
 * 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供）：与重放模块同口径
 *（utils/packetJsonFormat.ts）——只处理 Body 部分（Header 原样保留），紧凑↔格式化自动切换；
 * 非 JSON 静默忽略（与重放一致）。
 */
function ctxFormatJson(): void {
  if (!editor) return
  const r = formatPacketJsonText(editor.getValue() || '')
  if (!r) return
  editor.setValue(r.text)
  editor.focus()
}

/**
 * 切换「自动计算 Content-Length」（2026-12-29 用户需求）：开始测试时按最终报文（载荷替换后）
 * 的实际 body 长度重算 CL。直接改主模块传入的 settings（响应式对象，保存配置时落盘）。
 */
function toggleAutoContentLen(): void {
  props.settings.autoContentLen = !props.settings.autoContentLen
}

/**
 * 发送到重放模块：把当前报文交给「数据包重放」（App tab 6，v-show 常驻挂载、始终在监听）。
 * 编码安全：全程只传 **base64 原始字节**（eventBus 是渲染进程内存事件，无编码转换），
 * 重放端 `receivePacket` 走 rawBase64 → Uint8Array 逐字节还原。
 * 与拦截面板/漏洞测试配置**同一条通道**（`newTask:sendToReplayRaw`），不另起协议。
 */
async function ctxSendToReplay(): Promise<void> {
  if (!editor) return
  const text = ctxPacketText()
  if (!text.trim()) {
    $alert.warning(t('common.tip'), t('Brute.Alert.NoPacket'))
    return
  }
  const target = parseRequestTarget(text, !!curStep.value?.isHttps)
  // 真实连接地址（2026-12-03）：步骤有「真实连接地址」覆写时它是准的（报文 Host 头可能
  // 与连接地址不同，Host 头篡改验证场景）；未覆写回退报文解析。发送到重放必须带上。
  const realHost = normalizeConnectHost(curStep.value?.targetHost || '') || target.connectHost
  // 二进制步骤（2026-10-09）：rawBase64 必须来自**重建后的原始字节**，
  // 不能用 textToBase64(text) —— 后者走 TextEncoder（UTF-8）会把 0x80-0xFF 逐字节改写，
  // 且这里 text 已被 CRLF 归一到 LF，上传的文件到重放模块就废了。
  const bytes = props.stepBytes?.(props.activeStep)
  const rawB64 = curStep.value?.binary && bytes && bytes.length
    ? bytesToBase64(bytes)
    : textToBase64(text)
  eventBus.emit('newTask:sendToReplayRaw', {
    Domain: realHost,
    URL: target.target,
    Method: parseMethodFromRequest(text) || target.method || 'GET',
    Proto: target.isHttps ? 'HTTPS' : 'HTTP',
    requestText: text,           // 非空校验与兜底文本（重放端最终按 rawBase64 重算）
    rawBase64: rawB64,           // ← 唯一真实数据：base64 原始字节，跨组件传递不损坏
  })
  window.dispatchEvent(new CustomEvent('ai-goto-replay')) // 切到「数据包重放」页签（App.vue tab 6）
  $alert.success(t('Brute.Packet.Ctx.SendToReplay'), t('NewWebTask.InterceptReplaySent'), 2500)
}

/**
 * 右键菜单「插入变量」候选：当前步骤**之前**各步提取器产出的引用名（$步号.名字，步号 0 起）。
 * 只有后面的步骤才能引用前面的提取值 —— 当前步骤与后续步骤的提取器不列（第 1 步因此为空、
 * 整项禁用）。suffix 带该提取变量最近一次试跑的实际值（括号预览），用户不用猜提取的是什么。
 */
const insertVarList = computed(() => {
  const out: Array<{ ref: string; title: string; preview: string }> = []
  for (let i = 0; i < props.activeStep; i++) {
    for (const ex of props.steps[i]?.extractors || []) {
      const ref = '$' + i + '.' + ex.name
      const val = props.dryRunSteps.find((s) => s.Index === i)?.Extracts?.[ref] || ''
      out.push({
        ref,
        title: t('Brute.Step.Tab', { n: i + 1 }),
        preview: val.length > 28 ? val.slice(0, 27) + '…' : val,
      })
    }
  }
  return out
})

/**
 * 编辑器右键菜单（3.516 通用菜单树）：后续新功能直接往这个数组里挂 item/子菜单即可。
 *
 * 3.561（用户需求）**固定分组与顺序**：
 *   设为变量 → 插入变量（提取） ── 设为载荷源 → Payload 处理 ── 格式化 JSON（2026-11-07） ──
 *   发送到重放模块 ── 撤销 ── 剪切 → 复制 → 粘贴 ── 删除 ── 清空变量 → 清空数据包
 * 每一项都带 `icon`（见 js/utils/bruteForce/bruteCtxIcons.ts）；编辑类动作带 `keys`
 * 显示**与 CodeMirror 原生快捷键同源**的按键提示（撤销 Ctrl+Z / 剪切 Ctrl+X / 复制 Ctrl+C /
 * 粘贴 Ctrl+V / 删除 Delete），提示只是"告知"，实际动作走各自 handler —— 两边行为一致
 * （撤销走 `execCommand('undo')`、删除走 `execCommand('delCharAfter')`，与按键是同一条命令）。
 */
const editorCtxItems = computed<CtxMenuItem[]>(() => [
  {
    key: 'setvar',
    label: t('Brute.Packet.Action.SetVar'),
    icon: 'setvar',
    disabled: !ctxMenu.canSetVar,
    action: () => setSelectionAsVariable(),
  },
  {
    key: 'insertref',
    label: t('Brute.Packet.Action.InsertVar'),
    icon: 'insertvar',
    disabled: insertVarList.value.length === 0,
    title: insertVarList.value.length === 0 ? t('Brute.Packet.InsertNone') : '',
    children: insertVarList.value.map((v) => ({
      key: 'ref-' + v.ref,
      label: v.ref,
      mono: true,
      title: v.title,
      suffix: v.preview ? '(' + v.preview + ')' : '',
      action: () => insertChainRef(v.ref),
    })),
  },
  { key: 'div-1', divider: true },
  // 3.530：设为载荷源 —— 选中文本变变量并绑定一个载荷源；无选区时在光标处直接插入
  // 自动命名 token（用户补充需求），所以此项常可用
  {
    key: 'setsrc',
    label: t('Brute.Packet.Ctx.SetSource'),
    icon: 'setsrc',
    title: t('Brute.Packet.Ctx.SetSourceTip'),
    // 3.542：二级菜单 = ②Payload 设置「载荷源」下拉的**同一份类型清单**（同一 PAYLOAD_KINDS、
    // 同一 Brute.Kind.* 文案、同一顺序，逐项一致）。不再列"已有源实例"——每个变量/函数式 token
    // 都会自动建源，同类型源在菜单里就是一排重复的「列表（一行一个）」，既无辨识度、用户自建的
    // 源节点侧也用不上；也不再套一层「新建载荷源…」（3.537 的两段式随本次一并撤回）。
    children: PAYLOAD_KINDS.map((k) => ({
      key: 'newkind-' + k,
      label: t('Brute.Kind.' + k),
      action: () => createSourceAndBind(k),
    })),
  },
  // 3.530：Payload 处理 —— 给选区/光标所在变量绑定的载荷源追加一条处理规则（链尾，多层按序生效）
  {
    key: 'addproc',
    label: t('Brute.Packet.Ctx.AddProc'),
    icon: 'addproc',
    disabled: !ctxMenu.canProc,
    title: ctxMenu.canProc ? t('Brute.Packet.Ctx.AddProcTip') : t('Brute.Packet.Ctx.AddProcNone'),
    children: PROCESS_KINDS.map((k) => ({
      key: 'proc-' + k,
      label: t('Brute.Proc.' + k),
      action: () => applyProcessorToSelection(k),
    })),
  },
  { key: 'div-2', divider: true },
  // 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供）：与重放模块同口径
  //（utils/packetJsonFormat.ts）——只处理 Body、紧凑↔格式化自动切换，非 JSON 静默忽略
  {
    key: 'formatjson',
    label: t('common.formatJson'),
    icon: 'formatjson',
    action: () => ctxFormatJson(),
  },
  { key: 'div-jsonfmt', divider: true },
  // 设置（2026-12-29 用户需求）：自动计算 Content-Length —— 开始测试时按实际 body 长度重算 CL。
  // 与重放模块「发送设置」同一套全局开关语义（默认开），只是这里是爆破模块自己的设置。
  {
    key: 'settings',
    label: t('Brute.Packet.Ctx.Settings'),
    icon: 'settings',
    children: [
      {
        key: 'autocl',
        label: t('Brute.Packet.Ctx.AutoContentLength'),
        title: t('Brute.Packet.Ctx.AutoContentLengthTip'),
        checked: !!props.settings.autoContentLen,
        action: () => toggleAutoContentLen(),
      },
    ],
  },
  {
    key: 'sendreplay',
    label: t('Brute.Packet.Ctx.SendToReplay'),
    icon: 'replay',
    title: t('Brute.Packet.Ctx.SendToReplayTip'),
    action: () => { void ctxSendToReplay() },
  },
  { key: 'div-3', divider: true },
  {
    key: 'undo',
    label: t('common.undo'),
    icon: 'undo',
    keys: 'Ctrl+Z',
    disabled: !ctxMenu.canUndo,
    action: () => ctxUndo(),
  },
  { key: 'div-4', divider: true },
  {
    key: 'cut',
    label: t('common.cut'),
    icon: 'cut',
    keys: 'Ctrl+X',
    disabled: !ctxMenu.canSetVar,
    action: () => { void ctxCut() },
  },
  {
    key: 'copy',
    label: t('common.copy'),
    icon: 'copy',
    keys: 'Ctrl+C',
    action: () => { void ctxCopy() },
  },
  {
    key: 'paste',
    label: t('common.paste'),
    icon: 'paste',
    keys: 'Ctrl+V',
    action: () => { void ctxPaste() },
  },
  {
    key: 'selectall',
    label: t('common.selectAll'),
    icon: 'selectall',
    keys: 'Ctrl+A',
    action: () => ctxSelectAll(),
  },
  // 编码/解码 二级菜单（2026-10-31）：自动识别/Base64/URL/Hex/位运算/HASH…，
  // 算法与「编码解码」模块同源；只处理选区、原位替换、Ctrl+Z 可撤销（utils/packetCodecMenu.ts）。
  { key: 'div-codec', divider: true },
  ...buildCodecCtxItems({ getCm: () => editor, isEnabled: () => ctxMenu.canSetVar }),
  { key: 'div-5', divider: true },
  {
    key: 'del',
    label: t('common.delete'),
    icon: 'delete',
    keys: 'Delete',
    action: () => ctxDelete(),
  },
  { key: 'div-6', divider: true },
  {
    key: 'clearvars',
    label: t('Brute.Packet.Action.ClearVars'),
    icon: 'clearvars',
    disabled: variableNames.value.length === 0,
    action: () => onClearVars(),
  },
  {
    key: 'clearpacket',
    label: t('Brute.Packet.Ctx.ClearPacket'),
    icon: 'clearpacket',
    action: () => ctxClearPacket(),
  },
])

/** 通用菜单回调：关菜单 → 执行动作 */
function onCtxPick(it: CtxMenuItem) {
  closeCtxMenu()
  it.action?.()
}

// ── 菜单本体视口收口（2026-10-31）：openCtxMenu 里是按"菜单约 470px 高"的固定估算收口，
//    编码/解码子树挂进来后菜单更高，贴近窗口底部右键时下半截仍会冲出窗口 ⇒ 渲染后按
//    实际尺寸平移修正（菜单每次打开重建 DOM ⇒ 开时收口一次即可）。
const bfpCtxMenuEl = ref<HTMLElement | null>(null)
watch(() => ctxMenu.show, (show: boolean) => {
  if (!show) return
  nextTick(() => clampFloatMenuInViewport(bfpCtxMenuEl.value))
})

/** 右键插入提取变量引用：在光标处插入 §$步号.名字§（overlay 高亮自动着色，渲染时由节点替换） */
function insertChainRef(ref: string) {
  closeCtxMenu()
  if (!editor) return
  const at = editor.getCursor()
  editor.replaceRange(wrapAsToken(ref), at, null, 'bf-insertref')
  editor.focus()
}

/** 压测模式总开关（2026-10-31 用户需求）= ②Payload 设置「启用压力测试」（stress.Enabled）：
 *  开 → 「立即执行」发起压力测试而非爆破（按钮气泡/文案随之切换）。原①下方开关已删除。 */
const stressOn = computed(() => props.stress.Enabled)

/** 当前模式的一句话说明（放在"立即执行"下面，避免选错模式）。
 *  压力测试模式优先（2026-10-30）：提示压测的配置入口与多步报文的限制。 */
const modeHint = computed(() => {
  if (props.stress.Enabled) {
    return t('Brute.Hint.StressMode')
  }
  if (props.attackMode === 'sharedDict') return t('Brute.Hint.SharedDict')
  if (props.attackMode === 'splitDict') return splitDictTip.value
  if (props.attackMode === 'pitchfork') return t('Brute.Hint.Pitchfork')
  return t('Brute.Hint.ClusterBomb')
})

/** 「按分隔符拆分」标签旁气泡：解释该模式 + 当前变量数对应的拆段数 */
const splitDictTip = computed(() => t('Brute.Hint.SplitDict', { n: Math.max(1, props.variableNames.length) }))

// 提取器面板：就地改一条提取器（主模块持有 steps 事实源）
function patchExtractor(k: number, patch: Record<string, any>) {
  const ex = curStep.value?.extractors[k]
  if (!ex) return
  emit('patch-extractor', props.activeStep, ex.id, patch)
}
</script>

<style src="@/components/css/BruteForce/BrutePacketTab.css" scoped></style>
<style src="@/components/css/BruteForce/BruteSwitch.css" scoped></style>
<style src="@/components/css/HlightHttpEditor.css" scoped></style>
