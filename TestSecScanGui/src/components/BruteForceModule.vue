<!--
  文件名: BruteForceModule.vue
  功能: 「爆破列表」模块主组件（Burp Intruder 式：数据包 + 变量 → 载荷/处理 → **节点爆破** → 海量结果虚表）
  位置: 左侧树「专项漏洞」分区、「数据包重放」下方（App.vue tab 8100）

  三个页签：
    ① 数据包      —— 原始 HTTP 报文编辑（语法高亮）+ 选中文本设为变量（§名字§ 占位符）
    ② Payload 设置 —— 载荷源（文件/随机/顺序/组合…）+ payload 处理链 + 其他设置（节点/线程/重试/关键字…）
    ③ 爆破列表    —— 进度条 + **虚表**（百万~千万行）+ 选中行的请求/响应报文

  执行位置（2026-10-05 起）：**在用户选中的扫描节点上跑**（二级指令 httpBrute，控制器按白名单转发）。
    · GUI 负责：载荷生成与处理链（含"执行JS"，只能在 JS 引擎里跑）、结果展示与差异还原；
    · 节点负责：组合展开、协程池并发、重试/延时/重定向跟随、关键字匹配、**结果包差异压缩**后分批回传；
    · 「本机直发（Electron）」已于 2026-10-06（3.498）从 UI 移除（用户需求）——执行固定走扫描节点，
      未选节点时提示；本机兜底代码（startLocal / PacketEncoder 一套）保留备用。

  结果存储（utils/bruteForce/bruteStore.ts）：
    · 列式类型化数组 + 文本池，结果行只存"载荷下标 + 状态码/长度/耗时/重试/标志 + 基线引用 + 补丁"；
    · 响应包以「基线 + 行级补丁」保存（相同即空补丁），点行时才还原 —— 见 bruteDiff.ts。
-->
<template>
  <div class="bf-root">
    <!-- ══════════ 顶部页签 ══════════ -->
    <div class="bf-header">
      <div class="bf-tabs">
        <!-- 2026-10-31（用户需求）：页签说明长文本改用 TipBubble 气泡（悬停页签即弹出） -->
        <TipBubble :content="$t('Brute.Tab.PacketHint')">
          <button class="bf-tab" :class="{ active: activeTab === 'packet' }" @click="activeTab = 'packet'">
            <span>①</span>{{ $t('Brute.Tab.Packet') }}
            <span v-if="variableNames.length" class="bf-tab-count">{{ variableNames.length }}</span>
          </button>
        </TipBubble>
        <TipBubble :content="$t('Brute.Tab.PayloadHint')">
          <button class="bf-tab" :class="{ active: activeTab === 'payload' }" @click="activeTab = 'payload'">
            <span>②</span>{{ $t('Brute.Tab.Payload') }}
            <span v-if="sources.length" class="bf-tab-count">{{ sources.length }}</span>
          </button>
        </TipBubble>
        <!-- 返回包处理（3.500 用户需求）：关键字 + 其他设置；3.502 补序号 ③（原③爆破列表顺延为④） -->
        <TipBubble :content="$t('Brute.Tab.ResponseHint')">
          <button class="bf-tab" :class="{ active: activeTab === 'response' }" @click="activeTab = 'response'">
            <span>③</span>{{ $t('Brute.Payload.TabResponse') }}
          </button>
        </TipBubble>
        <TipBubble :content="$t('Brute.Tab.ListHint')">
          <button class="bf-tab" :class="{ active: activeTab === 'list' }" @click="activeTab = 'list'">
            <span>④</span>{{ $t('Brute.Tab.List') }}
            <span v-if="rowCount" class="bf-tab-count">{{ rowCount }}</span>
          </button>
        </TipBubble>
        <!-- 压力测试（2026-10-30）：紧挨爆破列表，复用当前数据包作为压测请求模板。 -->
        <TipBubble :content="$t('Brute.Tab.StressHint')">
          <button class="bf-tab" :class="{ active: activeTab === 'stress' }" @click="activeTab = 'stress'">
            <span>⑤</span>{{ $t('Brute.Tab.Stress') }}
          </button>
        </TipBubble>
      </div>

      <div class="bf-header-right">
        <span class="bf-node-tag" :class="{ 'is-remote': !!settings.selectedNode }" :title="nodeLabel">
          {{ nodeLabel }}
        </span>
        <TipBubble :content="$t('Brute.Alert.PersistOff')">
          <button class="bf-tab" :disabled="running" @click="saveConfig(true)">{{ $t('Brute.Action.Save') }}</button>
        </TipBubble>
      </div>
    </div>

    <!-- ══════════ 页签内容 ══════════ -->
    <div class="bf-body">
      <BrutePacketTab
          v-show="activeTab === 'packet'"
          v-model:templateText="templateText"
          :steps="steps"
          :active-step="activeStep"
          :variable-names="variableNames"
          :bindings="bindings"
          :sources="sources"
          :active="props.active && activeTab === 'packet'"
          :node-arr="GConfig.ScanNodeArr"
          :settings="settings"
          :stress="stressConf"
          :running="running"
          :starting="startBusy"
          :paused="paused"
          :dry-running="dryRunning"
          :dry-run-steps="dryRunSteps || []"
          :plan-info="planInfo"
          :step-bytes="stepBytesAt"
          v-model:attackMode="attackMode"
          @update:activeStep="activeStep = $event"
          @rename-variable="renameVariable"
          @remove-variable="removeVariable"
          @clear-variables="clearVariables"
          @add-step="addStep"
          @remove-step="removeStep"
          @patch-step="patchStep"
          @add-extractor="addExtractor"
          @remove-extractor="removeExtractor"
          @patch-extractor="patchExtractor"
          @add-source="onAddSource"
          @bind-source="onBindSource"
          @append-processor="onAppendProcessor"
          @dry-run="dryRun"
          @start="startAttack"
          @stop="stopAttack"
          @pause-toggle="togglePause"
      />

      <BrutePayloadTab
          v-show="activeTab === 'payload'"
          :variable-names="payloadVarNames"
          :var-steps="attackMode === 'sharedDict' ? {} : varStepMap"
          :shared="attackMode === 'sharedDict'"
          :bindings="bindings"
          :sources="sources"
          :json-vars="jsonVars"
          :json-auto-names="jsonAutoNames"
          :running="running"
          :starting="startBusy"
          :plan-info="planInfo"
          :stress="stressConf"
          :split="attackMode === 'splitDict'"
          :split-source-id="settings.splitSourceId"
          :split-delimiter="settings.sharedDelimiter"
          @start="startAttack"
          @stop="stopAttack"
          @set-json-escape="setJsonEscape"
          @update:split-source-id="settings.splitSourceId = $event"
      />

      <!-- 返回包处理（3.500）：返回匹配字符（3.503 重做） + 其他设置（3.504 起节点/模式/HTTPS 不再重复显示） -->
      <BruteResponseTab
          v-show="activeTab === 'response'"
          :settings="settings"
          :steps="steps"
          :stress-on="stressConf.Enabled"
      />

      <BruteResultTab
          v-show="activeTab === 'list'"
          :paused="paused"
          :store="store"
          :store-version="storeVersion"
          :progress="progress"
          :keywords="settings.keywords"
          :keyword-items="settings.keywordItems"
          :keyword-use-regex="settings.keywordUseRegex"
          :running="running"
          :ctx="attackCtx"
          :step-total="chainEnabled(steps) ? steps.length : 0"
          @clear="clearResults"
          @stop="stopAttack"
          @pause-toggle="togglePause"
          @imported="onResultsImported"
      />

      <!-- 压力测试（2026-10-30 重做）：第⑤页签 = 测试报告中心（上方任务列表 + 下方报告）。
           配置已并入①②③页签：请求模板 = 当前报文、负载模型在②、成功判定在③、
           多节点自动分布在①执行栏；启动走①「立即执行」下方的压测模式开关。 -->
      <BruteStressTab
          v-show="activeTab === 'stress'"
          :active="props.active && activeTab === 'stress'"
          :node-arr="GConfig.ScanNodeArr"
      />
    </div>

    <!-- ══════════ 底部状态栏 ══════════ -->
    <div class="bf-statusbar">
      <span class="bf-status-item">
        {{ $t('Brute.Status.Vars') }}<span class="bf-status-strong">{{ variableNames.length }}</span>
      </span>
      <span class="bf-status-item">
        {{ $t('Brute.Status.Total') }}<span class="bf-status-strong">{{ planInfo.total.toLocaleString() }}</span>
      </span>
      <span class="bf-status-item" :class="{ 'bf-status-warn': planInfo.error === 'tooLarge' }">
        {{ planInfo.error ? $t('Brute.Status.PlanErr.' + planInfo.error) : $t('Brute.Status.PlanOk') }}
      </span>
      <span class="bf-status-item">
        {{ $t('Brute.Status.Done') }}<span class="bf-status-strong">{{ progress.done.toLocaleString() }}</span>/{{ progress.total.toLocaleString() }}
      </span>
      <span class="bf-status-item bf-status-err" v-if="progress.failed">
        {{ $t('Brute.Status.Failed') }}<span class="bf-status-strong">{{ progress.failed.toLocaleString() }}</span>
      </span>
      <span class="bf-status-item bf-status-warn" v-if="prepText">{{ prepText }}</span>
      <!-- 右键「Payload 处理」追加提示（3.533）：几秒后消失，引导到 ②Payload 设置 调整 -->
      <span class="bf-status-item bf-status-ok" v-if="procTip">{{ procTip }}</span>
      <span class="bf-status-item" v-if="running">{{ $t('Brute.Status.RunningOn', { node: nodeLabel }) }}</span>
      <span class="bf-status-item" style="margin-left:auto">{{ $t('Brute.Status.Hint') }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, shallowRef, reactive, computed, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BrutePacketTab from '@/components/subcomponent/BruteForce/BrutePacketTab.vue'
import BrutePayloadTab from '@/components/subcomponent/BruteForce/BrutePayloadTab.vue'
import BruteResponseTab from '@/components/subcomponent/BruteForce/BruteResponseTab.vue'
import BruteResultTab, { type AttackCtx } from '@/components/subcomponent/BruteForce/BruteResultTab.vue'
import BruteStressTab from '@/components/subcomponent/BruteForce/BruteStressTab.vue'
// 2026-10-31（用户需求）：页签/保存按钮改用 TipBubble 悬停气泡（长文本说明不再用原生 title）
import TipBubble from '@/components/other/TipBubble.vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { eventBus } from '@/components/js/utils/eventBus.ts'
import { $alert } from '@/components/js/utils/alert'
import { buildRawHttpRequest } from '@/components/js/tools'
import { normalizeReplayPacket } from '@/components/js/utils/replayPacketText'
import {
  tokenNames, renderTemplate, toCrlf, toLf, buildRedirectRequest, splitSharedLine, unwrapTokens, unwrapToken,
  parseTokens, parseFnToken, renameTokenInTemplate,
  itemsToKeywordText, keywordTextToItems, parseRequestTarget,
  reconstructPacketBytes, binaryTemplateBytes, bytesToBase64, latin1Bytes, latin1Text,
  normalizeConnectHost,
  type TemplateToken,
} from '@/components/js/utils/bruteForce/bruteTemplate.ts'
import {
  generateFromSource, applyProcessors, applyProcessorsSync, canProcessSync, sourceSize,
} from '@/components/js/utils/bruteForce/brutePayload.ts'
import {
  buildPlan, runAttack, planBruteShards, type BruteShardPlan,
} from '@/components/js/utils/bruteForce/bruteEngine.ts'
import {
  jsonEscapeValue, varInJsonAny,
} from '@/components/js/utils/bruteForce/bruteJson.ts'
import {
  BruteResultStore, PacketEncoder, ROW_FLAG_ERROR, ROW_FLAG_REDIRECT, ROW_FLAG_RETRY_MATCHED, ROW_FLAG_TRUNCATED,
  type CompactRow,
} from '@/components/js/utils/bruteForce/bruteStore.ts'
import { applyWireItems } from '@/components/js/utils/bruteForce/bruteRowView.ts'
import {
  MAX_ATTACK_TOTAL,
} from '@/components/js/utils/bruteForce/bruteTypes.ts'
import {
  splitLines,
} from '@/components/js/utils/bruteForce/brutePayload.ts'
import {
  defaultSettings, defaultSource, defaultProcessor, nextId, defaultStep, defaultExtractor, chainEnabled, isChainRefName,
  FN_KINDS, KIND_FNS, fnArgsToSource, sourceToFnArgs,
  type AttackMode, type BruteProgress, type BruteSettings, type BruteStep, type BruteExtractor,
  type HttpBruteItemWire,
  type HttpBrutePushWire, type HttpBruteVarWire, type HttpBruteWire, type HttpBruteStepWire,
  type HttpBruteDryRunWire, type HttpBruteDryRunResultWire, type PayloadKind, type PayloadProcessKind, type PayloadSource,
} from '@/components/js/utils/bruteForce/bruteTypes.ts'
import { sendLocalRequest, decodeBodyBase64, withTimeout } from '@/components/js/utils/bruteForce/bruteTransport.ts'
import { pageEncoding } from '@/components/js/utils/pageEncoding.ts'
// 压力测试并入（2026-10-30）：启动/暂停/停止走控制器托管指令（StressTaskStart/Pause/Stop），
// 报告/列表在⑤页签；爆破运行结束后由 BruteRunRecorder 采样上报 BruteRecordSave 落报告。
// 2026-10-31 晚：压测逐请求结果（StressTaskRows）与聚合推送（StressTaskPush）实时回填
// ④爆破列表结果表/进度条 —— 压测在爆破列表里的呈现与普通爆破完全同口径。
import { dropStressRows, getStressRowsPage, onStressPush, onStressRows, pauseStress, startStress, stopStress } from '@/components/js/utils/stress/stressApi.ts'
import { defaultStressConf, type StressConf, type StressResultRow, type StressSuccessRule, type StressTaskRowsPush } from '@/components/js/utils/stress/stressTypes.ts'
import { parsePacketForStress, validateStressConf } from '@/components/js/utils/stress/stressMath.ts'
import { BruteRunRecorder, type BruteRecordConf } from '@/components/js/utils/stress/bruteRecord.ts'
// 共享报文编码链（与「新建Web任务 > 拦截数据包」「数据包重放」同一份，2026-10-09）：
//   装载报文时用它判定"是不是二进制包"并按页面编码（Auto = 自动识别）解码，
//   保证「爆破列表」的数据包编码口径与全 GUI 一致。
import { looksBinary, splitHeaderText, decodePacketTextSync, isBinaryCharset, charsetForTextDecode } from '@/components/js/utils/packetCharset.ts'
import { decodePacketInWorker } from '@/components/js/utils/packetCodecClient.ts'
import { PACKET_KEEP_MAX } from '@/components/js/utils/bruteForce/bruteDiff.ts'

const { t } = useI18n()

/**
 * active：本模块所在的**应用页签**（App tab 8100）是否可见。
 *
 * 为什么必须由外面传：本模块用 `v-show` 常驻挂载，编辑器在"整块 display:none"时就创建好了，
 * CodeMirror 量到的视口是 0..0；若不告诉它"现在可见了"，**应用启动后第一次打开爆破列表
 * 只会渲染第一行、变量高亮全无**（真机实测：视口停在 0..0，切一次页签内的子标签才恢复）。
 * 与 `CodeAuditResultPanel` 的 `:active="selectedTab === 4000 + index"` 是同一个套路。
 * 默认 true：本模块被单独挂载（如测试）时不因为没传而永不刷新。
 */
const props = withDefaults(defineProps<{
  active?: boolean
  /**
   * 3.538 动态实例初始载荷：App.vue 在「发送到爆破列表」仲裁为"新建动态实例"时，
   * 把原始 eventBus 载荷直接作为 prop 传入，实例挂载后立即吸收（走 acceptBrutePacket）。
   * 静态实例（tab 8100）不传 —— App 仲裁时对它直接调 expose 的 acceptBrutePacket。
   */
  initialPacket?: any
}>(), { active: true })

// ───────────────────────── 状态 ─────────────────────────

const activeTab = ref<'packet' | 'payload' | 'response' | 'list' | 'stress'>('packet')

/** 左侧树「压力测试」入口：切到本模块第⑤页签（2026-10-30）。 */
function openStressTab(): void {
  activeTab.value = 'stress'
}
/**
 * 步骤链（3.506）：每步一条报文模板。单步骤 = 旧单包行为；
 * chainEnabled（多步 / 有提取器 / once / 判定 / 中止条件）时下发 Steps 走节点链式执行。
 */
const steps = ref<BruteStep[]>([defaultStep(nextId('s'))])
/** 步骤工作台当前编辑的步骤下标（①数据包页签） */
const activeStep = ref(0)
/** 试跑（httpBrute-dryrun）状态与结果 */
const dryRunning = ref(false)
const dryRunSteps = ref<HttpBruteDryRunResultWire['Steps']>([])
const dryRunId = ref('')

/**
 * 当前编辑步骤的模板文本（v-model 代理）：
 * 编辑器/外部注入只读写 steps[activeStep].template，事实源始终在 steps 里。
 */
const templateText = computed<string>({
  get: () => steps.value[activeStep.value]?.template ?? '',
  set: (v) => {
    const s = steps.value[activeStep.value]
    if (s) s.template = v
  },
})

// ───────────────────── 二进制步骤的原始字节旁路表（2026-10-09） ─────────────────────
//
// 为什么不在 `BruteStep` 上直接挂 `Uint8Array`：`steps` 是 `ref([...])`，Vue 会对字段做
// 深层响应式代理 —— 一张 2MB 的图片会被逐字节 Proxy 化（内存暴涨 + 每次读写都走依赖收集），
// 而这批字节**从头到尾只读**、界面也不展示，没有任何理由进响应式系统。
// 因此只把 `binary: true` 这个布尔标记放进 `BruteStep`，字节键在 `step.id` 上、存在这个
// 非响应式 Map 里。步骤被删（remove-step）时同步清掉，避免长会话里残留大对象。
const stepRawBytes = new Map<string, Uint8Array>()

// 文本步骤的原始报文 base64 + 上次由编码链写入的文本（页面编码变更时重解用）。
// 只有"用户没改过模板"的步骤才会重解，避免切换编码覆盖用户编辑。
const stepPacketB64 = new Map<string, string>()
const stepDecodedText = new Map<string, string>()

/** 取某步骤的原始字节（无记录返回空数组 —— 走 latin1 兜底，绝不抛错） */
function rawBytesOf(step: BruteStep | undefined): Uint8Array {
  if (!step) return new Uint8Array(0)
  return stepRawBytes.get(step.id) || new Uint8Array(0)
}

/**
 * 某步骤的**待下发字节**：二进制步骤 = 原始字节 + 编辑器改动（字节保真重建，
 * 见 `reconstructPacketBytes`）；文本步骤 = `toCrlf(template)` 的 UTF-8 字节。
 *
 * 注意文本步骤这里也返回字节（供「发送到重放」等统一出口用），但**不走 wire** ——
 * 文本步骤仍以 `Template` 文本下发，由节点按 `BodyCharset` 编码请求体（既有行为不变）。
 */
function stepPacketBytes(step: BruteStep | undefined): Uint8Array {
  if (!step) return new Uint8Array(0)
  if (step.binary) return reconstructPacketBytes(rawBytesOf(step), step.template)
  return latin1Bytes(toCrlf(step.template))
}

/** 按下标取待发字节（①数据包页签「发送到重放模块」的字节通道用；见 BrutePacketTab.stepBytes） */
function stepBytesAt(idx: number): Uint8Array {
  return stepPacketBytes(steps.value[idx])
}
/** 变量名 → 载荷源 id */
const bindings = reactive<Record<string, string>>({})
/**
 * 变量名 → 是否做 JSON 转义（2026-10-08，用户需求：勾选框**绑定每个变量**）。
 *
 * 为什么挂在变量上而不是载荷源上：载荷源可以被多个变量绑定（`载荷源每个变量只能选择一种`
 * 不等于"每个变量独占一个源"，共享源是常态），而"这个变量的取值要不要转义"取决于
 * **它在报文里的位置**（是不是 JSON 字符串里），跟载荷源没关系。
 *
 * 不勾 = 原样填充（既有行为，零回归）；勾了 = 该变量的载荷在处理链**之后**做一次 JSON 转义
 * （位置在后是有意的：处理链可能产出引号/反斜杠，转义必须是进报文前最后一道）。
 */
const jsonVars = reactive<Record<string, boolean>>({})
/**
 * 用户在本次会话里**手动点过**开关的变量（自动识别不再覆盖它们）。
 *
 * 为什么要这个集合：自动识别是"跟着报文位置走"的派生行为，若无豁免集合，
 * 用户手动关掉转义后只要报文一动（哪怕只是改了别处）就被自动改回去 ——
 * 用户会认为开关坏了。与工作区既有约定一致（"加自动 XX 时必须配套用户手动意图豁免集合"）。
 * 会话级即可：不落盘（3.538 起爆破数据本就不持久化），下次进来重新按报文识别更符合预期。
 * 用 reactive(new Set)（不是普通 Set）：`jsonAutoNames` 是 computed，要靠它感知"某变量转为手动"。
 */
const jsonManual = reactive(new Set<string>())
/** 载荷源列表 */
const sources = ref<PayloadSource[]>([])
/** 运行设置（节点/关键字/线程/重试/负载均衡…） */
const settings = reactive<BruteSettings>(defaultSettings())
const attackMode = ref<AttackMode>('clusterBomb')
/**
 * HTTPS（3.523 起为**主步骤**的代理视图）：报文里没写协议时按它判断。
 * 3.523 起每个步骤各自持有 isHttps（stepper 里的 pill 切换，写 patch-step），
 * 这里只读写主步骤（第一个非 once 且有内容的步骤，与 RequestTemplate 同源），
 * 供旧协议顶层 IsHttps / 本地直发 / 兼容读取使用。
 */
const mainStep = () => steps.value.find((x) => !x.once && x.template.trim()) || steps.value[0]
const isHttps = computed({
  get: () => !!mainStep()?.isHttps,
  set: (v: boolean) => { const s = mainStep(); if (s) s.isHttps = v },
})

/**
 * 结果存储（列式 + 差异压缩；每次开跑重建）。
 *
 * **必须是 shallowRef**：`ref()` 会把实例做深层响应式代理，于是每写一行结果
 * （文本池数组元素、驻留 Map、基线数组）都要走一遍依赖收集与副作用调度 ——
 * 真机实测：5,000 行跑到 2,600 行左右引擎就被自己的写操作拖死（进度条不动、
 * 状态仍显示"爆破中"，而同样的代码在 Node 里 20 万行只要 0.2 秒）。
 * 变更通知统一走下面的 storeVersion（虚表按它重绘），实例本身不需要响应式。
 */
const store = shallowRef<BruteResultStore | null>(null)
/** 结果版本号：每批结果 +1，驱动虚表重绘 */
const storeVersion = ref(0)
const progress = reactive<BruteProgress>({ total: 0, done: 0, success: 0, failed: 0, retried: 0, hits: 0, running: false, cycleRound: false })
const running = ref(false)
/** 暂停中（不再发起新请求；节点与本机两条路径都支持） */
const paused = ref(false)
/**
 * 启动进行中（2026-11-01 用户需求）：「立即执行」从点击到真正开始之间有一段异步流程
 * （载荷构建几秒 + 压测 Start 网络往返），期间 running/stressRunning 都还是 false，
 * 按钮不置灰用户会连点导致重复开跑。点击即置 true，流程结束（无论成败）在 finally 里复位。
 */
const startBusy = ref(false)
/** 载荷准备进度（生成 + 处理链；大载荷要几秒，界面上给个可见的进度） */
const prepText = ref('')
/** 右键「Payload 处理」追加提示（3.533）：追加后在底部状态条显示几秒，引导到 ②Payload 设置 调整 */
const procTip = ref('')
let procTipTimer: any = 0
let stopFlag = false
/** 本次攻击的上下文（模板 + 载荷），点行时用它重建请求包 */
const attackCtx = ref<AttackCtx | null>(null)
/** 节点模式下的本次攻击 ID（回包匹配 + 停止用；多节点分布时 = 第一个分片的 ID） */
const attackId = ref('')
let stopTimer: any = 0

// ───────────────────────── 多节点自动分布（2026-10-31 用户需求：普通爆破同样生效） ─────────────────────────
//
// 「多节点自动分布」勾选后普通爆破按**切载荷数组**分片（planBruteShards）：每个节点收到自己那份
// 连续切片，协议零改动、新旧节点都兼容。结果回流时按 shard 做三件平移，④结果表/报文基线才是全局口径：
//   · Vals：节点回的是它本地切片的下标 → 加回 cuts 起点（offsets）；
//   · BaseID：各节点的报文基线编号独立 → 经 baseMap 映射成 GUI 存储的全局编号（不能直接混用一张表）；
//   · Idx：各节点都从 0 起编号 → 按 GUI 到达顺序重编（单节点模式保持节点原序号不变）。

/** 一条在线分片（节点）的运行态：聚合计数 + 基线映射 + 完成/停止标记 */
interface BruteShardState {
  id: string
  node: string
  nodeName: string
  offsets: number[]
  baseMap: Map<number, number>
  agg?: { done: number; success: number; failed: number; retried: number; hits: number }
  finished?: boolean
  stopped?: boolean
}
let bruteShards = new Map<string, BruteShardState>()
let shardBaseSeq = 0
let shardRowSeq = 0

/** 分片帧 → 全局帧：Vals 加偏移 + BaseID 映射 + Idx 按到达顺序重编 */
function translateShardItems(shard: BruteShardState, items: HttpBruteItemWire[]): HttpBruteItemWire[] {
  return items.map((it) => {
    let baseId = it.BaseID | 0
    if (baseId >= 0) {
      let g = shard.baseMap.get(baseId)
      if (g === undefined) {
        g = shardBaseSeq++
        shard.baseMap.set(baseId, g)
      }
      baseId = g
    }
    return {
      ...it,
      Idx: shardRowSeq++,
      Vals: (it.Vals || []).map((v, k) => v + (shard.offsets[k] || 0)),
      BaseID: baseId,
    }
  })
}

/** 汇总所有分片的最新计数 → 进度条（节点计数是各自的绝对值，求和即全局） */
function sumShardProgress(): { done: number; success: number; failed: number; retried: number; hits: number } | null {
  if (!bruteShards.size) return null
  const sum = { done: 0, success: 0, failed: 0, retried: 0, hits: 0 }
  for (const s of bruteShards.values()) {
    if (!s.agg) continue
    sum.done += s.agg.done
    sum.success += s.agg.success
    sum.failed += s.agg.failed
    sum.retried += s.agg.retried
    sum.hits += s.agg.hits
  }
  return sum
}

// ───────────────────────── 压力测试模式（2026-10-30 并入爆破列表） ─────────────────────────

/**
 * 负载模型/压测参数：②Payload 设置「负载模型」卡片直接编辑这份响应式对象；
 * 启动压测时与当前报文（请求模板）、③成功判定拼成 StressConf 下发控制器。
 */
const stressConf = reactive<StressConf>(defaultStressConf())
/** 当前压测任务（启动成功后切到⑤页签看进度与报告；停止/暂停用它） */
const stressTaskId = ref('')
const stressRunning = ref(false)
const stressPaused = ref(false)

// ───────────────── 压测逐请求结果回填④爆破列表（2026-10-31 晚，用户需求） ─────────────────
// 控制器把节点的结果行原样转发（StressTaskRows，会话态不落库）；这里按 TaskIde 过滤后
// 转成与 httpBrute-push 同构的 HttpBruteItemWire 灌 BruteResultStore —— 爆破列表表格、
// 载荷列、状态/长度/耗时列、点行看报文，全部复用爆破的既有渲染路径。
let stressRowSeq = 0   // 行展示序号（到达顺序重编，与多分片爆破同策略）
let stressBaseSeq = 0  // 响应截断文本的基线编号（每行自带整包语义）
/** 成功规则下标 → keywordItems 数组下标（hits 高亮列与爆破同口径）；启动压测时冻结 */
let stressRuleKwIdx: number[] = []

/** 成功规则下标 → keywordItems 数组下标（与 stressSuccessRules() 的行序一一同序） */
function stressRuleKeywordIndices(): number[] {
  const idx: number[] = []
  ;(settings.keywordItems || []).forEach((it, i) => {
    if (it.enabled && it.markSuccess && String(it.text || '').trim()) idx.push(i)
  })
  return idx
}

/** StressTaskRows 帧 → 爆破列表结果行
 *  合并批处理（2026-11-02）：节点收尾会连续倒出大量行帧（10 万行 ≈ 数十帧），逐帧
 *  map+写入+storeVersion++ 会把渲染进程主线程占满（实测 render-process-gone 崩溃），
 *  且界面上"已结束"状态被排在行帧之后。改为 80ms 合并窗口：多帧攒一批，一次写入、
 *  一次版本自增。 */
let pendingStressRows: StressResultRow[] = []
let stressFlushTimer = 0
const STRESS_ROWS_FLUSH_MS = 80
/** 单次写入上限：超大批次（如 10 万行一次攒满）分批写入，主线程不会单批长时间卡住 */
const STRESS_ROWS_BATCH_MAX = 5000

function flushStressRows(): void {
  if (stressFlushTimer) { clearTimeout(stressFlushTimer); stressFlushTimer = 0 }
  if (!pendingStressRows.length) return
  const rows = pendingStressRows.length > STRESS_ROWS_BATCH_MAX
    ? pendingStressRows.splice(0, STRESS_ROWS_BATCH_MAX)
    : (() => { const all = pendingStressRows; pendingStressRows = []; return all })()
  writeStressRowBatch(rows)
  // 还有余量：让出事件循环再写下一批（每批独立版本自增，虚表按可见行重绘，代价可控）
  if (pendingStressRows.length) stressFlushTimer = window.setTimeout(flushStressRows, 16)
}

function writeStressRowBatch(rows: StressResultRow[]): void {
  const st = store.value
  if (!st) return
  const items = rows.map((r) => {
    let baseId = -1
    let full: string | undefined
    // 响应基线引用（2026-11-02，与爆破结果同款）：节点把相同响应压成 BaseID 引用，
    // Snippet 非空 = 本行携带该基线全文（先 putBaseAt 登记再引用）；
    // BaseID 缺省（旧节点）或 -1（基线已满/无响应文本）时按旧语义独立存储。
    if (r.Snippet) {
      if (typeof r.BaseID === 'number' && r.BaseID >= 0) {
        baseId = r.BaseID
        full = r.Snippet
      } else {
        baseId = stressBaseSeq++
        full = r.Snippet
      }
    } else if (typeof r.BaseID === 'number' && r.BaseID >= 0) {
      baseId = r.BaseID
    }
    return {
      Idx: stressRowSeq++,
      Vals: (r.Vals || []).map(Number),
      Status: r.Status | 0,
      Length: r.Length | 0,
      TimeMs: Math.round(r.TimeMs || 0),
      Retries: 0,
      Flags: r.ErrKind ? ROW_FLAG_ERROR : 0,
      Hits: (r.RuleHits || []).map((i) => stressRuleKwIdx[i]).filter((v) => v !== undefined),
      Err: r.ErrKind || '',
      BaseID: baseId,
      Full: full,
    }
  })
  if (applyWireItems(st, items) > 0) {
    storeVersion.value++
    let hits = 0
    for (const it of items) if (it.Hits.length > 0) hits++
    progress.hits += hits
  }
}

// ───────────────────────── 压测明细分页同步（2026-11-02，百万级全量明细） ─────────────────────────
// 控制器把节点高速回传的行存内存池；GUI 按页拉取（运行中 2s 增量，结束后连续补齐），
// 每页 1 万行一次写入 —— 明细容量不再受单帧/单秒带宽限制，也不再有实时大帧堵塞。
// 行池是会话态（控制器重启即失），爆破列表「清空」/同页重跑会同步释放控制器内存。
const STRESS_ROWS_PAGE_LIMIT = 10000
let stressRowOffset = 0
let stressRowSyncTimer = 0
let stressRowSyncBusy = false

function stopStressRowSync(): void {
  if (stressRowSyncTimer) { clearTimeout(stressRowSyncTimer); stressRowSyncTimer = 0 }
}

function scheduleStressRowSync(delayMs: number): void {
  stopStressRowSync()
  stressRowSyncTimer = window.setTimeout(() => { stressRowSyncTimer = 0; void syncStressRowsOnce() }, delayMs)
}

async function syncStressRowsOnce(): Promise<void> {
  if (stressRowSyncBusy) return
  const taskIde = stressTaskId.value
  if (!taskIde || !store.value) return
  stressRowSyncBusy = true
  let nextDelay = 2000
  try {
    const page = await getStressRowsPage({ TaskIde: taskIde, Offset: stressRowOffset, Limit: STRESS_ROWS_PAGE_LIMIT })
    if (!page) { nextDelay = 2000 } // 超时/瞬时失败：稍后重试（任务结束时还会触发一次立即同步）
    else if (page.Rows && page.Rows.length) {
      writeStressRowBatch(page.Rows)
      stressRowOffset += page.Rows.length
      const total = Number(page.Total) || 0
      if (page.Done && stressRowOffset >= total) nextDelay = -1 // 已收齐
      else nextDelay = page.Done ? 200 : 1000 // 收尾补齐更快，运行中 1s 一页
    } else {
      const total = Number(page.Total) || 0
      if (page.Done && stressRowOffset >= total) nextDelay = -1
      else nextDelay = 1000
    }
  } finally {
    stressRowSyncBusy = false
  }
  if (nextDelay >= 0) scheduleStressRowSync(nextDelay)
}

function startStressRowSync(): void {
  stressRowOffset = 0
  stopStressRowSync()
  scheduleStressRowSync(300)
}

function handleStressRowsPush(p: StressTaskRowsPush): void {
  // 只按本次压测会话过滤，**不看 stressRunning**：节点收尾的补发行帧常在结束帧之后才到
  // （finish 的 20000 行/轮倒空），按运行中状态过滤会把收尾行整批丢掉（2026-11-02）。
  if (p.TaskIde !== stressTaskId.value) return
  if (!store.value) return
  for (const r of p.Rows) pendingStressRows.push(r)
  if (!stressFlushTimer) stressFlushTimer = window.setTimeout(flushStressRows, STRESS_ROWS_FLUSH_MS)
}

/** StressTaskPush 帧 → 进度条/状态（压测运行期间④爆破列表与普通爆破同一套进度） */
function handleStressLivePush(p: { TaskIde: string; TotalSent: number; TotalSuccess: number; TotalFailed: number; TotalRetried: number; Status: number; Finished?: boolean }): void {
  if (p.TaskIde !== stressTaskId.value) return
  // 结束帧：把合并窗口里剩下的行立即写入（否则最后一批要等 80ms 定时器/或丢失渲染时机），
  // 并立即触发一次明细补齐（控制器行池可能还有未拉取的行）
  if (p.Finished || p.Status >= 3) {
    flushStressRows()
    scheduleStressRowSync(0)
  }
  // 旧版对端（控制器/节点）回包可能缺这些计数字段（如 TotalRetried 后加），缺省时保留上次值——
  // 写入 undefined 会让④结果表 progress.retried.toLocaleString() 渲染崩溃（与下方分片聚合的 ?? 同口径）
  progress.done = p.TotalSent ?? progress.done
  progress.success = p.TotalSuccess ?? progress.success
  progress.failed = p.TotalFailed ?? progress.failed
  progress.retried = p.TotalRetried ?? progress.retried
  if (p.Finished || p.Status >= 3) {
    stressRunning.value = false
    stressPaused.value = false
    progress.running = false
  }
}

/**
 * 爆破运行报告采集器（2026-10-30，"所有测试都留最终报告"）：
 * 非响应式 —— 只在结果批次里逐条喂入（纯数值累加，进响应式系统纯属浪费），
 * 结束帧后 finish() 组装 BruteRecordSaveReq 一次性上报控制器落报告。
 * recorderMarkSuccess = 本次攻击"标记为成功"的关键字下标集合（Hits 下标 = keywordItems 数组下标）；
 * recorderConf = 开跑瞬间的配置快照（报告"测试条件"数据源）。
 */
let recorder: BruteRunRecorder | null = null
let recorderMarkSuccess = new Set<number>()
let recorderConf: BruteRecordConf | null = null

/** 来自控制器的全局配置（扫描节点列表 / 抓包下行代理），与「数据包重放」同源 */
const GConfig = reactive<any>({ ScanNodeArr: [], proxyUrl: '' })

// ───────────────────────── 节点列表自愈拉取（3.524） ─────────────────────────
// 控制器只在 GUI 注册握手时推一次 GetSetConfig；扫描节点**后上线**不会推送 —— 用户
// 先开控制器+GUI、后启动节点时，设置页（打开时主动拉）能看到节点在线，而本模块的
// 「数据包>扫描节点」下拉一直是空。修法：模块挂载/进入数据包页签时主动拉一次，
// 列表仍为空时每 5s 轮询（拿到节点或开始运行即停），与设置页的兜底同思路。

function requestNodeList() {
  const api: any = (window as any).api
  if (!api?.TcpSend) return
  const req = { CommandA: 'GetGuiConfig', Data: {} }
  void api.TcpSend('MainGui', 'GetGuiConfig', '', '', JSON.stringify(req))
}

let nodePollTimer: any = 0
function stopNodePoll() {
  if (nodePollTimer) { clearInterval(nodePollTimer); nodePollTimer = 0 }
}
function startNodePoll() {
  if (nodePollTimer) return
  nodePollTimer = window.setInterval(() => {
    if ((GConfig.ScanNodeArr || []).length > 0 || running.value) { stopNodePoll(); return }
    requestNodeList()
  }, 5000)
}

/** 进入数据包页签：无条件拉一次（顺带刷新在线状态），列表为空则同时启动轮询 */
function refreshNodeListOnActive() {
  requestNodeList()
  if ((GConfig.ScanNodeArr || []).length === 0) startNodePoll()
}

watch(() => GConfig.ScanNodeArr, (arr: any) => {
  const list = Array.isArray(arr) ? arr : []
  // 拿到节点即停轮询（3.524）
  if (list.length > 0) stopNodePoll()
  // 3.498：未选节点时自动补选第一个（只在为空时补选——用户已选的节点即使暂时掉线也不悄悄替换）
  if (!settings.selectedNode && list.length > 0 && list[0]?.NodeUUID) {
    settings.selectedNode = list[0].NodeUUID
  }
})

const BRUTE_FILE = 'brute_force.json'
/** 本机直发单次请求硬超时（覆盖发出去了但没回包的情况） */
const LOCAL_SEND_TIMEOUT_MS = 35000

// ───────────────────────── 计算属性 ─────────────────────────

/**
 * 模板里出现的变量名（按出现顺序去重）——只有真正写在报文里的变量才参与攻击。
 * 3.506 链式：取**全部步骤**的并集（后续步骤引用前面的提取变量不算载荷变量）。
 */
const variableNames = computed<string[]>(() => {
  const seen = new Set<string>()
  for (const s of steps.value) {
    for (const n of tokenNames(s.template)) {
      // §$步号.名字§ = 提取变量引用（步号 0 起），不算载荷变量：不进载荷绑定、不计入请求数组合
      if (isChainRefName(n)) continue
      seen.add(n)
    }
  }
  return [...seen]
})

const rowCount = computed(() => {
  void storeVersion.value
  return store.value ? store.value.length : 0
})

/**
 * 变量 → 出现的步骤序号列表（3.509）：多步请求时区分"这个变量属于第几步"，
 * ②Payload 页签的变量下拉/徽章据此标注（S1=步骤1）。
 */
const varStepMap = computed<Record<string, number[]>>(() => {
  const map: Record<string, number[]> = {}
  steps.value.forEach((st, i) => {
    for (const n of tokenNames(st.template)) {
      ;(map[n] ||= []).push(i + 1)
    }
  })
  return map
})

const sourceById = (id: string): PayloadSource | undefined => sources.value.find((s) => s.id === id)

/**
 * 「使用同一字典」的通用变量（2026-12-26 重做，用户口径）：该模式下②Payload 设置的变量栏
 * **只有这一个变量**，它绑定的载荷源就是全部变量共用的字典 —— 报文里不管有几个 §变量§，
 * 每一轮都取同一行载荷填进所有变量，请求数 = 字典行数。
 * 它只是 bindings 的键，不进报文；带前导双下划线，避免与报文里的真实变量名撞键。
 */
const SHARED_VAR = '__shared__'

/** 变量 → 载荷源（未绑定时退回第一个载荷源，界面上会提示未绑定） */
function boundSource(name: string): PayloadSource | undefined {
  if (attackMode.value === 'sharedDict') return sharedSource()
  return sourceById(bindings[name] || '') || sources.value[0]
}

/** 使用同一字典时选用的载荷源（②里「通用变量」绑定的那个；未指定则用第一个） */
function sharedSource(): PayloadSource | undefined {
  return sourceById(bindings[SHARED_VAR] || '') || sources.value[0]
}

/** 按分隔符拆分时选用的载荷源（①执行栏下拉；未指定则用第一个） */
function splitSource(): PayloadSource | undefined {
  return sourceById(settings.splitSourceId || '') || sources.value[0]
}

/** 按分隔符拆分 / 使用同一字典：都在 GUI 侧展开成 N 个等长数组，节点按"行行对齐"跑 */
function usesEqualArrays(): boolean {
  return attackMode.value === 'sharedDict' || attackMode.value === 'splitDict'
}

/** ②Payload 设置变量栏显示的变量：使用同一字典 = 只有「通用变量」；其余模式 = 报文里的真实变量 */
const payloadVarNames = computed<string[]>(() =>
  attackMode.value === 'sharedDict' ? (variableNames.value.length ? [SHARED_VAR] : []) : variableNames.value
)

/**
 * 攻击计划预览（变量数 / 各载荷条数 / 总请求数 / 错误码）。
 * 「使用同一字典」的条数 = 该字典的行数（所有变量每一轮取同一行），等价于"行行对齐"。
 */
const planInfo = computed(() => {
  const names = variableNames.value
  const limit = effectiveMaxRows()
  if (usesEqualArrays()) {
    const src = attackMode.value === 'splitDict' ? splitSource() : sharedSource()
    const lines = src ? sourceSize(src) : 0
    const sizes = names.map(() => lines)
    const plan = buildPlan(names, sizes, 'pitchfork', limit)
    return { varNames: names, sizes, total: plan.total, error: plan.error, max: limit }
  }
  const sizes = names.map((n) => {
    const src = boundSource(n)
    return src ? sourceSize(src) : 0
  })
  const plan = buildPlan(names, sizes, attackMode.value, limit)
  return { varNames: names, sizes, total: plan.total, error: plan.error, max: limit }
})

const nodeLabel = computed(() => {
  // 2026-10-06（3.498）：本机直发已从 UI 移除，未选节点时显示「未选择扫描节点」
  if (!settings.selectedNode) return t('Brute.Node.None')
  const node = (GConfig.ScanNodeArr || []).find((n: any) => n?.NodeUUID === settings.selectedNode)
  return node ? `${t('Brute.Node.Remote')} ${node.NodeName}（${node.NodeIP}）` : t('Brute.Node.Remote')
})

// ───────────────────────── 载荷源增删 / 变量改名 ─────────────────────────

function addSource(kind: PayloadKind = 'list') {
  const id = 'P' + (sources.value.length + 1) + '_' + nextId('').slice(-3)
  sources.value.push(defaultSource(kind, id))
  return id
}

function removeSource(id: string) {
  const i = sources.value.findIndex((s) => s.id === id)
  if (i < 0) return
  sources.value.splice(i, 1)
  // 解除引用该载荷源的变量绑定，避免残留悬空 id
  for (const name of Object.keys(bindings)) if (bindings[name] === id) delete bindings[name]
}

// ───────────────────────── 右键「设为载荷源 / Payload 处理」（3.530） ─────────────────────────
// 报文里 token 只是引用（§S{n}.名字§），载荷源与其处理链的事实源始终在 sources/bindings ——
// ②Payload 设置里的任何编辑（参数/处理链/删除源）都会实时反映到这些 token 的运行时取值上。

/** 右键「新建载荷源」：收下 GUI 侧生成的默认参数载荷源（随后在 ②Payload 设置里编辑参数） */
function onAddSource(src: PayloadSource) {
  if (!sources.value.some((s) => s.id === src.id)) sources.value.push(src)
}

/** 右键「设为载荷源 / Payload 处理」：变量 → 载荷源 绑定（覆盖式；与 ②里的绑定选择器同一事实源） */
function onBindSource(name: string, sourceId: string) {
  if (!name || !sourceId) return
  bindings[name] = sourceId
}

/**
 * 右键「Payload 处理」：给变量绑定源的**处理链尾部**追加一条默认规则（3.533 起处理链不再
 * 内联进报文）——追加后在底部状态条提示，用户到 ②Payload 设置 › Payload 处理 里调整
 * 顺序/参数（那里的列表是处理链的唯一事实源）。
 */
function onAppendProcessor(sourceId: string, kind: PayloadProcessKind) {
  const s = sources.value.find((x) => x.id === sourceId)
  if (!s) return
  if (!Array.isArray(s.process)) s.process = []
  s.process.push(defaultProcessor(kind))
  // 底部状态条提示（用户要求：每添加一条处理就提示一次，几秒后消失）
  const name = t('Brute.Proc.' + kind)
  procTip.value = t('Brute.Status.ProcAdded', { name })
  if (procTipTimer) clearTimeout(procTipTimer)
  procTipTimer = window.setTimeout(() => { procTip.value = '' }, 6000)
}

/** 变量改名：把**所有步骤**模板里的 §旧名§ 换成 §新名§（同名 token 会有多处） */
function renameVariable(oldName: string, newName: string) {
  const clean = String(newName || '').replace(/[§\r\n]/g, '').trim()
  if (!clean || clean === oldName) return
  if (variableNames.value.includes(clean)) {
    $alert.warning(t('common.tip'), t('Brute.Alert.DuplicateVar', { name: clean }))
    return
  }
  // 3.531：函数式 token（§base.fn(args)§）改名要**保留函数部分**（普通 split/join 会漏改）
  for (const s of steps.value) {
    s.template = renameTokenInTemplate(s.template, oldName, clean)
  }
  if (bindings[oldName] !== undefined) {
    bindings[clean] = bindings[oldName]
    delete bindings[oldName]
  }
  // 改名要带走 JSON 转义标记（与绑定同口径）：漏了的话用户改个名开关就自己弹回去了
  if (jsonVars[oldName] !== undefined) {
    jsonVars[clean] = jsonVars[oldName]
    delete jsonVars[oldName]
  }
  if (jsonManual.has(oldName)) { jsonManual.delete(oldName); jsonManual.add(clean) }
  for (const s of sources.value) {
    if (s.fromToken === oldName) s.fromToken = clean
  }
}

/**
 * 删除/清空变量（3.505 起回填原文；3.506 起作用范围 = **全部步骤**）：
 * 把各步骤模板里的 §名字§ 还原成名字本身（原始数据不丢）。
 * 函数式 token（§S1.v1.int(…)§）回填 base 去前缀的名字（函数部分本就是生成的，随 token 消失）；
 * 其专属源由 syncInlineSources 的孤儿清理移除。
 */
function removeVariable(name: string) {
  for (const s of steps.value) s.template = unwrapToken(s.template, name)
}

function clearVariables() {
  for (const s of steps.value) s.template = unwrapTokens(s.template)
}

/** 变量集合变化时：给新变量补默认绑定，清掉已不存在的变量的绑定 */
function syncBindings() {
  const names = payloadVarNames.value
  for (const n of names) {
    if (!bindings[n]) bindings[n] = sources.value[0]?.id || ''
  }
  for (const key of Object.keys(bindings)) {
    if (!names.includes(key)) delete bindings[key]
  }
  // JSON 转义标记同样只保留仍存在的变量（悬空键会让"改名后还带着旧标记"这种幽灵状态复活）
  for (const key of Object.keys(jsonVars)) {
    if (!names.includes(key)) { delete jsonVars[key]; jsonManual.delete(key) }
  }
}

// ───────────────────────── JSON 转义（2026-10-08，按变量） ─────────────────────────

/** 该变量当前是否要 JSON 转义（渲染/下发都读它；未设置 = 不转义） */
function jsonEscapeOf(name: string): boolean {
  return jsonVars[name] === true
}

/** 该变量的开关值是否来自**自动识别**（界面上给个「自动」小标，用户才知道不是自己勾的） */
function jsonAutoOf(name: string): boolean {
  return !jsonManual.has(name) && jsonVars[name] === true
}

/** 自动识别出来的变量名（传给②渲染「自动」小标；用数组而不是 Set，省得子组件依赖 Set 的响应式行为） */
const jsonAutoNames = computed(() => variableNames.value.filter((n) => jsonAutoOf(n)))

/**
 * 逐变量自动识别：token 是否落在报文的消息体 JSON 字符串里（体是 JSON 且该处引号未闭合）。
 * 只改"用户没手动动过"的变量（见 jsonManual 的说明）；值没变就不写，避免无谓的响应式触发。
 */
function refreshJsonEscape() {
  const names = variableNames.value
  const packets = steps.value.map((s) => s.template)
  for (const name of names) {
    if (jsonManual.has(name)) continue
    const want = varInJsonAny(packets, name)
    if ((jsonVars[name] === true) !== want) jsonVars[name] = want
  }
}

/** 用户手动切换：记入豁免集合（此后不再被自动识别覆盖） */
function setJsonEscape(name: string, on: boolean) {
  if (!name) return
  jsonManual.add(name)
  jsonVars[name] = !!on
}

// 报文或变量集合一变就重识别（同一 tick 内多次变更由 Vue 的批处理合并，不会抖动）
watch(
  [variableNames, () => steps.value.map((s) => s.template).join('\u0000')],
  refreshJsonEscape,
  { immediate: true },
)

// ───────────────────────── 函数式 token ⇄ 专属载荷源 双向同步（3.531） ─────────────────────────
//
// 报文里 `§base.fn(args)§` 的**参数是事实源**：
//   · 报文变化 → syncInlineSources：解析 token → 建专属源 / 把 args 写回源字段；孤儿专属源清理；
//   · ②Payload 设置改参数（sources 深度变化）→ rewriteInlineTokens：把新参数重写回报文 token；
// 两个方向都做幂等比较（值相同不动），改源→改token→写回源 时立刻收敛，不会乒乓。

/** 报文模板 → 专属载荷源：解析全部步骤里的函数式 token，同步 kind/参数/绑定，清理孤儿 */
function syncInlineSources() {
  const inline = new Map<string, { fn: string; args: string }>()
  for (const s of steps.value) {
    for (const t of parseTokens(s.template)) {
      const p = parseFnToken(t.name)
      if (p) inline.set(p.base, { fn: p.fn, args: p.args })
    }
  }
  // ① 建/同步专属源
  for (const [base, p] of inline) {
    const kind = FN_KINDS[p.fn]
    let src = sourceById(bindings[base])
    if (!src || src.fromToken !== base || src.kind !== kind) {
      // 没绑 / 绑的不是本变量的专属源 / 类型被改过 → 重建专属源（同 base 旧专属源的处理链保留）
      const keepProcess = src?.fromToken === base ? src!.process : []
      const fresh = fnArgsToSource(p.fn, p.args, 'P' + (sources.value.length + 1) + '_' + nextId('').slice(-3))
      if (!fresh) continue
      fresh.fromToken = base
      fresh.process = keepProcess
      if (src && src.fromToken === base) {
        Object.assign(src, fresh)          // 原地换成新类型/新参数（绑定 id 不变，②表单即时刷新）
      } else {
        sources.value.push(fresh)
        bindings[base] = fresh.id
      }
    } else {
      // 专属源已在：报文参数写回源字段（覆盖式；②表单因 v-model 响应式自动刷新）
      const fresh = fnArgsToSource(p.fn, p.args, src.id)
      if (fresh) {
        fresh.fromToken = base
        fresh.process = src.process
        Object.assign(src, fresh)
      }
    }
  }
  // ② 孤儿清理：专属源的 base 已不在任何报文里（变量被删/回填）→ 移除源并解绑
  for (let i = sources.value.length - 1; i >= 0; i--) {
    const s = sources.value[i]
    if (s.fromToken && !inline.has(s.fromToken)) {
      sources.value.splice(i, 1)
      if (bindings[s.fromToken] === s.id) delete bindings[s.fromToken]
    }
  }
}

/** 专属载荷源 → 报文模板：把参数变化重写进对应 token（幂等：token 参数已一致则不动）。
 *  3.533 起**处理链不再内联进报文**（管道段方案撤回，用户反馈不直观）——处理链的唯一
 *  事实源是②Payload 设置的 process[]；token 只保留载荷函数式 base.fn(args)。 */
function rewriteInlineTokens() {
  const byToken = new Map<string, PayloadSource>()   // base → 专属源
  for (const s of sources.value) if (s.fromToken) byToken.set(s.fromToken, s)
  if (byToken.size === 0) return
  for (const s of steps.value) {
    let tpl = s.template
    let changed = false
    for (const t of parseTokens(tpl)) {
      const p = parseFnToken(t.name)
      if (!p) continue
      const src = byToken.get(p.base)
      if (!src) continue
      const fn = KIND_FNS[src.kind]
      const args = sourceToFnArgs(src)
      if (fn === undefined || args === null) continue
      const want = p.base + '.' + fn + '(' + args + ')'
      if (t.name !== want) {
        // split/join 而非 replace：args 里可能含 `$`（file 路径等），replace 的替换串会特殊解释它
        tpl = tpl.split(t.raw).join('§' + want + '§')
        changed = true
      }
    }
    if (changed) s.template = tpl
  }
}

// ───────────────────────── 步骤链操作（①数据包步骤工作台，3.506） ─────────────────────────

function addStep() {
  steps.value.push(defaultStep(nextId('s')))
  activeStep.value = steps.value.length - 1
}

function removeStep(idx: number) {
  if (steps.value.length <= 1) return
  steps.value.splice(idx, 1)
  if (activeStep.value >= steps.value.length) activeStep.value = steps.value.length - 1
  pruneRawBytes()
}

/** 就地修改某一步的 once / judge / stopIfNot；judge 全局唯一（勾上一步，其余自动取消） */
function patchStep(idx: number, patch: Partial<BruteStep>) {
  const s = steps.value[idx]
  if (!s) return
  if (patch.judge) {
    for (const o of steps.value) o.judge = false
  }
  Object.assign(s, patch)
}

function addExtractor(stepIdx: number, ex: { name: string; from: string; regex: string; group: number }) {
  const s = steps.value[stepIdx]
  if (!s) return
  // 同名去重：换一个名字（选中即提取连点两次不该叠加同名提取器）
  let name = ex.name
  let i = 1
  while (s.extractors.some((x) => x.name === name)) { name = ex.name + '_' + (++i) }
  s.extractors.push({ ...defaultExtractor(nextId('e'), name), from: ex.from as BruteExtractor['from'], regex: ex.regex, group: ex.group })
}

function removeExtractor(stepIdx: number, id: string) {
  const s = steps.value[stepIdx]
  if (!s) return
  const i = s.extractors.findIndex((x) => x.id === id)
  if (i >= 0) s.extractors.splice(i, 1)
}

function patchExtractor(stepIdx: number, id: string, patch: Record<string, any>) {
  const ex = steps.value[stepIdx]?.extractors.find((x) => x.id === id)
  if (!ex) return
  if (typeof patch.name === 'string') {
    const clean = patch.name.replace(/[§\r\n]/g, '').trim()
    if (clean) ex.name = clean
  }
  if (patch.from === 'body' || patch.from === 'headers' || patch.from === 'status') ex.from = patch.from
  if (typeof patch.regex === 'string') ex.regex = patch.regex
  if (patch.group !== undefined) ex.group = Math.max(0, Math.trunc(Number(patch.group)) || 1)
}

watch(variableNames, syncBindings, { immediate: false })

// 函数式 token ⇄ 专属源 双向同步（3.531；3.533 起处理链不内联，token 只含 base.fn(args)）：
//   报文模板文本变化 → syncInlineSources（建专属源 / 写参数 / 清孤儿）；
//   专属源参数变化（②表单编辑）→ rewriteInlineTokens（重写 token）。
// 两方向幂等：值一致不动模板/源，改源→改token→写回源 时立刻收敛。
watch(() => steps.value.map((s) => s.template).join('\u0000'), syncInlineSources, { immediate: true })
watch(
    () => sources.value.map((s) => (s.fromToken ? s.id + '=' + s.kind + ':' + sourceToFnArgs(s) : '')).join('\u0000'),
    rewriteInlineTokens,
    { immediate: true },
)

// ───────────────────────── 配置持久化 ─────────────────────────

/**
 * 3.538（用户明确要求）：爆破列表里的数据**不保存到本地，重启后清空** —— 关闭全部落盘
 * （自动保存、启动加载、"保存"按钮写盘）。brute_force.json 不再读取也不再写入；
 * 恢复持久化只需把开关翻回 true（代码结构保留，勿删）。
 */
const BRUTE_PERSIST = false

async function saveConfig(manual = false) {
  if (!BRUTE_PERSIST) {
    // 手工点「保存」时明确告知（自动保存静默跳过，不打扰）
    if (manual) $alert.info(t('Brute.Action.Save'), t('Brute.Alert.PersistOff'))
    return
  }
  try {
    const payload = {
      version: 3,
      steps: steps.value,
      bindings: { ...bindings },
      sources: sources.value,
      settings: { ...settings },
      attackMode: attackMode.value,
      isHttps: isHttps.value,
    }
    const r: any = await (window as any).api?.replay?.write?.(BRUTE_FILE, JSON.parse(JSON.stringify(payload)))
    if (!r?.ok) {
      if (manual) $alert.error(t('common.tip'), t('Brute.Alert.SaveFailed', { msg: r?.error || '' }))
      return
    }
    if (manual) $alert.success(t('Brute.Action.Save'), t('Brute.Alert.Saved'))
  } catch (e: any) {
    if (manual) $alert.error(t('common.tip'), t('Brute.Alert.SaveFailed', { msg: e?.message || String(e) }))
  }
}

async function loadConfig() {
  if (!BRUTE_PERSIST) return   // 3.538：不落盘 → 启动不读旧文件，每次都是干净会话
  try {
    const r: any = await (window as any).api?.replay?.read?.(BRUTE_FILE)
    if (!r?.ok || !r.data) return
    const d: any = r.data
    // 步骤链（3.506）：新格式读 steps；旧格式（v2 的 templateText）迁移为单步骤
    if (Array.isArray(d.steps) && d.steps.length) {
      steps.value = d.steps.map((s: any) => ({
        ...defaultStep(s.id || nextId('s'), typeof s.template === 'string' ? s.template : ''),
        once: !!s.once,
        judge: !!s.judge,
        stopIfNot: typeof s.stopIfNot === 'string' ? s.stopIfNot : '',
        extractors: Array.isArray(s.extractors)
          ? s.extractors.filter((x: any) => x && typeof x === 'object').map((x: any) => ({
              ...defaultExtractor(x.id || nextId('e'), String(x.name || 'ex')),
              from: x.from === 'headers' || x.from === 'status' ? x.from : 'body',
              regex: String(x.regex || ''),
              group: Number(x.group) || 1,
            }))
          : [],
      }))
      activeStep.value = 0
    } else if (typeof d.templateText === 'string' && d.templateText) {
      steps.value = [defaultStep(nextId('s'), d.templateText)]
    }
    if (d.bindings && typeof d.bindings === 'object') {
      for (const k of Object.keys(d.bindings)) bindings[k] = String(d.bindings[k] || '')
    }
    if (Array.isArray(d.sources) && d.sources.length) {
      sources.value = d.sources.map((s: any) => {
        const src = { ...defaultSource(s.kind || 'list', s.id || nextId('P')), ...s }
        // 旧配置无 process 字段：`...s` 会用 undefined 覆盖打底的空数组 ——
        // ②addRule / ①右键追加处理都会在 push 时炸掉（用户实测），此处兜底
        if (!Array.isArray(src.process)) src.process = []
        return src
      })
    }
    if (d.settings && typeof d.settings === 'object') Object.assign(settings, defaultSettings(), d.settings)
    // 默认关键字回填（3.503）：旧配置里 keywords 缺失或为空串时补默认 5 个（error/access/syntax/Login/Not Found）；
    // 用户确实不想要任何关键字时把 5 行删到只剩一行也无法全空——语义见 CLAUDE.md 3.503 已知限制
    if (!settings.keywords || !settings.keywords.trim()) settings.keywords = defaultSettings().keywords
    // 3.519 逐关键字独立选项迁移：keywordItems 是唯一事实来源。
    // 旧配置（无 keywordItems 字段）按旧全局三布尔展开成 items；新配置重派生 keywords 文本防两份状态漂移
    if (!Array.isArray((d.settings as any)?.keywordItems)) {
      settings.keywordItems = keywordTextToItems(settings.keywords, {
        enabled: true,
        useRegex: !!settings.keywordUseRegex,
        excludeHeaders: !!settings.keywordExcludeHeaders,
        caseInsensitive: !!settings.keywordCaseInsensitive,
      })
    }
    settings.keywords = itemsToKeywordText(settings.keywordItems)
    // 3.522 关键字匹配范围默认勾选步骤 1：旧配置（无 matchSteps 字段）补 [0]；
    // 已有字段（含用户特意清空的 [] = 仅判定步）原样保留，尊重用户选择
    if (!Array.isArray((d.settings as any)?.matchSteps)) settings.matchSteps = [0]
    // 2026-12-26：「使用同一字典」改成不拆分语义，旧的"按分隔符拆分"归到 splitDict —— 老配置迁移
    const savedMode = d.attackMode === 'sharedDict' && !d.settings?.splitSourceId && d.settings?.sharedDelimiter
      ? 'splitDict' : d.attackMode
    if (savedMode === 'pitchfork' || savedMode === 'clusterBomb' || savedMode === 'sharedDict' || savedMode === 'splitDict') attackMode.value = savedMode
    if (typeof d.isHttps === 'boolean') isHttps.value = d.isHttps
    // 3.523 步骤级 https 迁移：旧配置的步骤无 isHttps 字段，统一按旧全局值回填（等价旧行为）；
    // 新配置里步骤已带各自 isHttps 的不动
    for (const s of steps.value) { if (s.isHttps === undefined) s.isHttps = isHttps.value }
  } catch (e: any) {
    console.warn('[BruteForce] 配置加载失败:', e?.message || e)
  }
}

let saveTimer: any = 0
watch(
  [steps, () => JSON.stringify(bindings), () => JSON.stringify(sources.value), () => JSON.stringify(settings), attackMode, isHttps],
  () => {
    if (saveTimer) clearTimeout(saveTimer)
    saveTimer = setTimeout(() => { void saveConfig(false) }, 800)
  },
  { deep: true },
)

// ───────────────────────── TCP 收发（节点结果流 + 全局配置） ─────────────────────────

/** 节点回包 / 全局配置（与重放模块同一条 tcpBus 广播，用 CommandA 二次过滤） */
function onTcpData(_c1: string, _c2: string, _c3: string, _c4: string, _source: string, data: any) {
  const msg: any = tcpBus.parseData(data)
  if (!msg || typeof msg !== 'object' || !msg.CommandA) return

  if (msg.CommandA === 'GetSetConfig') {
    const nodes: any = msg.Data?.UUIDConf?.GuiConfig?.ScanNodeArr
    GConfig.ScanNodeArr = Array.isArray(nodes) ? nodes : []
    // 2026-10-20：爆破请求统一走「设置 > 基础设置 > 安全测试代理地址」（2026-11-01 起更名
    // 「全局出口代理」，且控制器转发时会以保存值为权威覆写载荷 ProxyUrl——本快照只作展示/本机直发用）。
    //（原先是 CaptureDownProxyAddress，用户设置安全测试代理后爆破不生效）。
    GConfig.proxyUrl = msg.Data?.UUIDConf?.SecTestProxyAddress ?? ''
    return
  }

  if (msg.CommandA === 'httpBrute-err') {
    const d: any = msg.Data || {}
    // 3.538 多实例：本机可能同时挂载多个爆破实例（静态 8100 + 动态 5000+），都收同一条广播。
    // 带 ID 的错误只归发起该攻击的实例（原条件在本实例 attackId 为空时放行 → 会串扰别的实例的错误）；
    // 不带 ID 的错误只在"本实例正在跑"时处理，否则同样会串扰。
    if (d.ID) {
      if (!attackId.value || d.ID !== attackId.value) return
    } else if (!running.value) {
      return
    }
    const text = decodeBodyBase64(d.ResponseBody || '', 'utf-8') || d.Status || ''
    running.value = false
    progress.running = false
    attackId.value = ''
    // 启动失败的报告也要留痕（status=4 失败；采集器不存在则静默跳过）
    finishBruteRecord(4)
    $alert.warning(t('common.tip'), netErrorHint(t('Brute.Alert.NodeReject', { msg: text })))
    return
  }

  if (msg.CommandA === 'httpBrute-dryrun-result') {
    const d = msg.Data as HttpBruteDryRunResultWire
    if (!d || !d.ID || d.ID !== dryRunId.value) return
    finishDryRun(d)
    return
  }

  if (msg.CommandA === 'httpBrute-push') {
    const d = msg.Data as HttpBrutePushWire
    if (!d || !d.ID) return
    // 多节点自动分布（2026-10-31）：帧按分片 ID 匹配；单节点模式仍按 attackId 匹配
    const shard = bruteShards.get(d.ID)
    if (!shard && d.ID !== attackId.value) return

    // 收到任何一帧就算"节点有响应"：撤掉无响应看门狗
    clearSilenceTimer()

    // 结果**先落库**：结束帧之后仍可能到达（见下）；分片帧先做 Vals/BaseID/Idx 平移
    if (d.Items && d.Items.length) {
      const items = shard ? translateShardItems(shard, d.Items) : d.Items
      pushBatch(items)
      recordWireItems(items)
      storeVersion.value++
    }

    // 计数/暂停态只在"运行中"更新：
    // 控制器是多 worker 转发，**同一连接的帧可能乱序**（真机实测：结束帧比最后一批结果早到 5ms）。
    // 晚到的数据帧因此不再改动已定稿的计数（否则进度条会来回跳）。
    if (running.value) {
      if (typeof d.Paused === 'boolean') paused.value = d.Paused
      if (shard) {
        // 分片模式：各节点计数是**自己那份额**的绝对值 → 缓存后求和；已完成的分片不再改计数
        //（防乱序晚到帧把该份计数改小）；总进度条 = 各份之和，total 用 GUI 自己的全局计划数。
        if (!shard.finished) {
          shard.agg = {
            done: d.Done ?? 0,
            success: d.Success ?? 0,
            failed: d.Failed ?? 0,
            retried: d.Retried ?? 0,
            hits: d.Hits ?? 0,
          }
          const sum = sumShardProgress()
          if (sum) {
            progress.done = sum.done
            progress.success = sum.success
            progress.failed = sum.failed
            progress.retried = sum.retried
            progress.hits = sum.hits
          }
        }
        if (d.Finished) {
          shard.finished = true
          shard.stopped = !!d.Stopped
          if ([...bruteShards.values()].every((s) => s.finished)) {
            finishShardedAttack([...bruteShards.values()].some((s) => s.stopped))
          }
        }
      } else {
        if (typeof d.Total === 'number' && d.Total > 0) progress.total = d.Total
        progress.done = d.Done ?? progress.done
        progress.success = d.Success ?? progress.success
        progress.failed = d.Failed ?? progress.failed
        progress.retried = d.Retried ?? progress.retried
        progress.hits = d.Hits ?? progress.hits
      }
    }

    if (d.Finished && running.value && !shard) {
      running.value = false
      progress.running = false
      clearSilenceTimer()
      // 最终测试报告上报（2026-10-30）：完成=3 / 用户停止=5（与压测状态机同表）
      finishBruteRecord(d.Stopped ? 5 : 3)
      // **刻意不清 attackId**：晚到的结果帧还要靠它匹配才能落库；
      // 它会在下一次开跑时被新的 ID 覆盖（旧攻击的残留帧自然不再匹配）。
      if (stopTimer) { clearTimeout(stopTimer); stopTimer = 0 }
    }
  }
}

/** 多节点分布收尾：全部分片都回了结束帧（或停止兜底）后调用一次 */
function finishShardedAttack(stopped: boolean) {
  running.value = false
  progress.running = false
  clearSilenceTimer()
  finishBruteRecord(stopped ? 5 : 3)
  // 与单节点同口径：保留 bruteShards 与各分片 ID，晚到的结果帧仍按分片平移落库；
  // 下一次开跑时整体重建（旧分片的残留帧自然不再匹配）。
  if (stopTimer) { clearTimeout(stopTimer); stopTimer = 0 }
}

/** 把节点回传的一条结果落库（含基线登记；baseId<0 表示本条自带整包） */
function pushBatch(items: HttpBruteItemWire[]) {
  const st = store.value
  if (!st) return
  // 线格式 → 列式存储的映射是纯函数（bruteRowView.applyWireItems），
  // 这里只负责调用；跨语言契约测试见 tests/bruteWire.test.ts
  applyWireItems(st, items)
}

// ───────────────────────── 爆破主流程 ─────────────────────────

/** 未选节点时的提示（3.507 区分：节点列表为空 = 暂无可用节点；有节点未选 = 请选择） */
function noNodeWarn() {
  const hasAny = (GConfig.ScanNodeArr || []).length > 0
  $alert.warning(t('common.tip'), hasAny ? t('Brute.Alert.NoNode') : t('Brute.Alert.NoNodeAvailable'))
}

// ───────────────────────── 压力测试启动（2026-10-30 并入） ─────────────────────────

/**
 * 「成功认定标记符」勾选中的启用行（③返回包处理 > 返回匹配字符；2026-10-31 用户需求：
 * 成功判定唯一来源 —— 原「其他设置>成功判定」的成功状态码输入框已删除）。
 */
function successMarkedRows() {
  return (settings.keywordItems || []).filter((it) => it.enabled && it.markSuccess && String(it.text || '').trim())
}

/** 压测成功断言规则（每行一条：文本/正则/大小写/匹配位置原样透传，节点按 OR 语义判定） */
function stressSuccessRules(): StressSuccessRule[] {
  return successMarkedRows().map((it) => ({
    Text: String(it.text || '').trim(),
    UseRegex: !!it.useRegex,
    CaseInsensitive: !!it.caseInsensitive,
    Target: it.target || '',
  }))
}

/** 兼容旧节点的成功状态码串：匹配位置=状态码 的成功行文本（"200" / "200-399"）按逗号拼接 */
function successStatusText(): string {
  return successMarkedRows().filter((it) => it.target === 'status').map((it) => String(it.text || '').trim()).join(',')
}

/** 兼容旧节点的响应体成功关键字（多行）：匹配位置=响应包 的成功行文本逐行拼接 */
function successBodyKeywordText(): string {
  return successMarkedRows().filter((it) => !it.target).map((it) => String(it.text || '').trim()).join('\n')
}

/** 压测任务名（自动生成：目标 host + 当前时间，用户可在报告里辨认） */
function stressAutoTaskName(target: string): string {
  let host = target
  try { host = new URL(target).host } catch { /* 保留原文 */ }
  const now = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  const time = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} ${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`
  return t('Brute.Stress.AutoTaskName', { host, time })
}

/**
 * 启动压力测试（②「启用压力测试」总开关开启时，由「立即执行」/②执行按钮触发）：
 *   · 请求模板 = 主步骤报文（多步链只取主步骤 —— 压测协议是单请求模板，提示见 modeHint）；
 *   · 二进制主步骤 → 请求体走 base64（BodyBase64，节点按原始字节发）；
 *   · 分布：勾「多节点自动分布」= 控制器按目标分片（ShardMode=target）自动选节点（≤最多节点数）；
 *     不勾 = 只在选中节点上跑；
 *   · 成功判定：③返回匹配字符勾「成功认定标记符」的启用行（至少一行，启动前校验）。
 * 成功后自动切到⑤页签（任务列表置顶出现本任务，报告随跑随出）。
 */
async function startStressFlow() {
  const step = mainStepForWire()
  if (!step || !step.template.trim()) {
    activeTab.value = 'packet'
    $alert.warning(t('common.tip'), t('Brute.Alert.NoPacket'))
    return
  }
  // 压测载荷变量（2026-10-31 用户需求）：模板里的 §变量§ 按②选的载荷源**均匀轮转渲染** ——
  // 服务器有缓存时必须替换请求参数：节点第 seq 个请求取载荷集第 ((seq-1)*分片总数+分片号)%条数 个值，
  // 多节点分片错开、整体均匀覆盖载荷集。两类变量无法渲染，启动前拦截：
  //   · 链式引用 §$步.名§ —— 压测只取主步骤报文，没有步骤链上下文；
  //   · 未绑定载荷源的变量 —— 没有 Payload 可渲染。
  const toks = parseTokens(step.template)
  const uniqToks: TemplateToken[] = []
  const seenTok = new Set<string>()
  for (const tk of toks) {
    if (!seenTok.has(tk.name)) { seenTok.add(tk.name); uniqToks.push(tk) }
  }
  const chainRefs = uniqToks.filter((tk) => isChainRefName(tk.base))
  if (chainRefs.length) {
    activeTab.value = 'packet'
    $alert.warning(t('common.tip'), t('Brute.Alert.StressHasChainRef', { vars: chainRefs.map((tk) => '§' + tk.name + '§').join('、') }))
    return
  }
  const missingVars = uniqToks.filter((tk) => !boundSource(tk.base))
  if (missingVars.length) {
    activeTab.value = 'packet'
    $alert.warning(t('common.tip'), t('Brute.Alert.StressHasBruteVar', { vars: missingVars.map((tk) => '§' + tk.name + '§').join('、') }))
    return
  }
  const varBases = uniqToks.map((t) => t.base)
  const varBuilt = varBases.length ? await buildPayloads(varBases) : null
  if (varBases.length && !varBuilt) return // buildPayloads 内部已提示（源为空/处理链错误）
  const hasNodes = (GConfig.ScanNodeArr || []).length > 0
  if (!settings.selectedNode && !(settings.multiNodeAuto && hasNodes)) {
    activeTab.value = 'packet'
    noNodeWarn()
    return
  }
  const parts = parsePacketForStress(step.template, !!step.isHttps)
  if (parts.error || !parts.targets.length) {
    activeTab.value = 'packet'
    $alert.warning(t('common.tip'), t('Brute.Stress.Msg.PacketParseFailed'))
    return
  }
  // 成功判定校验（2026-10-31 用户需求）：至少要有一行勾「成功认定标记符」的启用行。
  // 否则节点把所有请求都记为断言失败（错误率 100% 直接熔断），压测结果没有意义；
  // 默认关键字表首行就是「状态码 200 + 成功认定」，正常开箱即过，删光成功行才会拦。
  if (!successMarkedRows().length) {
    activeTab.value = 'response'
    $alert.warning(t('common.tip'), t('Brute.Alert.NoSuccessMark'))
    return
  }
  // 同步校验全部通过后立即切到⑤压力测试页签（2026-11-01 用户需求）：后续载荷构建与
  // Start 网络往返期间界面就有"已受理"的反馈；按钮置灰由 startBusy 保证（防重复点击）。
  activeTab.value = 'stress'
  let body = parts.body
  let bodyBase64 = false
  if (step.binary) {
    // 二进制主步骤（latin1 字节透明文本）→ base64 原始字节，节点不再做文本编码
    body = bytesToBase64(latin1Bytes(body))
    bodyBase64 = true
  }
  const conf: StressConf = JSON.parse(JSON.stringify(stressConf))
  // 总开关即模式开关（2026-10-31 用户需求）：走到这里必然 Enabled=true（startAttack 已按它分流），
  // 面板施压参数随 conf 原样透传控制器（Enabled 一并下发仅作记录）。
  conf.Targets = parts.targets
  conf.Method = parts.method
  conf.Headers = parts.headers
  conf.Body = body
  conf.BodyBase64 = bodyBase64
  // 节点爆破/压测统一忽略证书错误（既有口径）；代理由控制器按 GUI 的全局出口代理回填
  conf.IgnoreTLS = true
  conf.SampleIntervalMs = 1000
  // 成功判定（2026-10-31 用户需求）：唯一来源 = ③返回匹配字符勾「成功认定标记符」的启用行。
  // SuccessRules 逐行下发（文本/正则/大小写/匹配位置，节点按 OR 判定）；同时把状态码域/响应包域
  // 拆填进旧字段 SuccessStatusCodes / SuccessKeyword，旧节点（不认识 SuccessRules）也能按
  // AND 语义跑个大概 —— 新节点 SuccessRules 非空时忽略旧字段。
  conf.SuccessRules = stressSuccessRules()
  conf.SuccessStatusCodes = successStatusText()
  conf.SuccessKeyword = successBodyKeywordText()
  // 规则下标 → keywordItems 下标的映射此刻冻结（与 SuccessRules 行序一致；
  // 启动等待期间用户改关键字表也不能让结果行的 hits 高亮错位）
  stressRuleKwIdx = stressRuleKeywordIndices()
  // 载荷变量（2026-10-31 用户需求）：模板 §变量§ → 载荷集随 conf 下发，节点按请求序号
  // 均匀轮转渲染（多节点分片错开）。载荷构建复用爆破同一套管线（源上限/处理链/JSON 转义）。
  if (varBuilt) {
    conf.Vars = uniqToks.map((t, i) => ({ Name: t.name, Payloads: (varBuilt.final[i] || []).slice(0, 100_000) }))
  }
  // 总发包数与施压模式（2026-11-02 重定义「循环」语义）：
  //   循环(cycle) —— **持续施压**：载荷按全局序号无限轮转，跑满「最长时长」或手动停止为止；
  //     总发包数不作配额（0），RoundSize=载荷组合总数（节点只采集第一轮明细、列表只显示
  //     第一轮，多轮照常施压与计数）。
  //   均分(even)/无变量 —— 配额驱动：总发包数=载荷组合总数，发完即停（最长时长兜底）。
  const comboSize = varBuilt
    ? varBuilt.final.reduce((acc, arr) => acc * Math.max(1, arr.length), 1)
    : 0
  if (conf.PayloadMode === 'cycle' && comboSize > 0) {
    conf.TotalRequests = 0
    conf.RoundSize = comboSize
    conf.LoadMode = 'vu'
  } else {
    if (varBuilt && conf.TotalRequests <= 0) conf.TotalRequests = comboSize
    conf.RoundSize = 0
    conf.LoadMode = conf.TotalRequests > 0 ? 'total' : 'vu'
  }
  if (settings.multiNodeAuto) {
    conf.NodeMode = 'auto'
    conf.NodeUUIDs = []
    conf.NodeWeights = {}
    conf.MaxNodes = Math.max(1, Math.min(64, Math.trunc(settings.maxNodes) || 4))
    conf.ShardMode = 'target'   // 用户要求：勾选即按目标自动分片
  } else {
    conf.NodeMode = 'manual'
    conf.NodeUUIDs = [settings.selectedNode]
    conf.NodeWeights = {}
    conf.MaxNodes = 1
    conf.ShardMode = 'auto'
  }
  const bad = validateStressConf(conf)
  if (bad) {
    activeTab.value = 'packet'
    $alert.warning(t('common.tip'), t(bad))
    return
  }
  const got = await startStress({ TaskName: stressAutoTaskName(parts.targets[0] || ''), Conf: conf })
  if (!got.ok || !got.result) {
    $alert.warning(t('common.tip'), t(`Brute.Stress.Err.${got.code || 'unknown'}`, { msg: got.error || '' }))
    return
  }
  // ④爆破列表与普通爆破同一套结果视图（2026-10-31 晚，用户需求：压测也要在爆破列表出数据）：
  // 压测开跑即重建存储/上下文/进度，节点随指标帧回传的逐请求结果行实时灌表 ——
  // 载荷列按下标从冻结的载荷集渲染、点行重建报文/看响应，全部复用爆破既有渲染路径。
  stressRowSeq = 0
  stressBaseSeq = 0
  pendingStressRows = []
  if (stressFlushTimer) { clearTimeout(stressFlushTimer); stressFlushTimer = 0 }
  // 同页面重跑（2026-11-02）：释放上一任务在控制器的行内存（新任务 TaskIde 不同，
  // 控制器侧按 guiUUID 也会兜底清理）。同步任务 ID 立即切换，避免旧池继续被拉取。
  if (stressTaskId.value && stressTaskId.value !== got.result.TaskIde) {
    void dropStressRows(stressTaskId.value)
  }
  stopStressRowSync()
  store.value = new BruteResultStore({ varCount: uniqToks.length, maxRows: effectiveMaxRows() })
  storeVersion.value++
  attackCtx.value = {
    varNames: uniqToks.map((tk) => tk.name),
    payloads: varBuilt ? varBuilt.final : [],
    rawPayloads: varBuilt ? varBuilt.raw : [],
    template: mainStepTemplate(),
    urlEncode: settings.urlEncodePayload,
    binary: mainStepBinary(),
    rawBytes: mainStepBinary() ? rawBytesOf(mainStepForWire()) : undefined,
  }
  // 进度条（2026-11-02）：cycle 持续施压模式按「第一轮」循环显示（done % RoundSize），
  // total 取 RoundSize；均分/时长模式沿用总发包数。
  progress.cycleRound = conf.PayloadMode === 'cycle' && conf.RoundSize > 0
  Object.assign(progress, {
    total: progress.cycleRound ? conf.RoundSize : conf.TotalRequests,
    done: 0, success: 0, failed: 0, retried: 0, hits: 0, running: true,
  })
  stressTaskId.value = got.result.TaskIde
  stressRunning.value = true
  stressPaused.value = false
  startStressRowSync()
  // 任务此刻才落库（2026-11-01 用户需求）：页签是校验通过后就先切过来的，当时任务还不存在、
  // 首次 loadList 拉不到 —— Start 回包即通知⑤页签重拉任务列表，不等首帧指标推送
  eventBus.emit('stressTaskListDirty')
  activeTab.value = 'stress'
}

// ───────────────────────── 爆破测试报告采集（2026-10-30，所有测试都留最终报告） ─────────────────────────

/** 开跑时建采集器：配置快照 + 「成功」关键字下标集合（Hits 下标 = keywordItems 数组下标）。
 *  多节点分布时分片节点名以逗号拼接进 NodeName（报告可读），NodeUUID 留空表示非单节点执行。 */
function beginBruteRecording(total: number, shards: BruteShardPlan[] = []) {
  const step = mainStepForWire()
  const parsed = parseRequestTarget(step?.template || '', !!step?.isHttps)
  const node = (GConfig.ScanNodeArr || []).find((n: any) => n?.NodeUUID === settings.selectedNode)
  recorderMarkSuccess = new Set<number>()
  ;(settings.keywordItems || []).forEach((it, i) => {
    if (it.enabled && it.markSuccess) recorderMarkSuccess.add(i)
  })
  recorderConf = {
    LoadMode: 'brute',
    Target: parsed.target || parsed.host || '',
    Method: parsed.method || 'GET',
    IsHttps: !!step?.isHttps,
    NodeUUID: shards.length > 1 ? '' : (settings.selectedNode || 'gui'),
    NodeName: shards.length > 1
      ? shards.map((s) => s.nodeName).join(', ')
      : (node?.NodeName || ''),
    Threads: Math.max(1, Math.trunc(settings.threads) || 10),
    AttackMode: attackMode.value,
    Vars: variableNames.value.length,
    SuccessStatusCodes: successStatusText(),
    SuccessKeywords: successMarkedRows().map((it) => String(it.text || '').trim()).filter(Boolean),
    TimeoutSec: 30,
    FollowRedirect: !!settings.followRedirect,
    // 预览只留首行 + Host 头（避免 Cookie 等敏感头进报告）
    Preview: (step?.template || '').split(/\r?\n/).slice(0, 2).filter(Boolean).join('\n'),
  }
  recorder = new BruteRunRecorder()
  recorder.begin(total)
}

/** 结果批次喂入采集器（httpBrute-push 每帧调用；无采集器 = 旧路径/非本实例） */
function recordWireItems(items: HttpBruteItemWire[]) {
  if (!recorder) return
  for (const it of items) recorder.onWireItem(it, recorderMarkSuccess)
}

/**
 * 结束帧：组装并上报最终报告（fire-and-forget；失败只记日志，不影响界面）。
 * status 与压测状态机同表：3=完成 4=失败 5=用户停止。
 */
function finishBruteRecord(status: number) {
  const rec = recorder
  recorder = null
  if (!rec || !recorderConf) return
  const req = rec.finish({
    conf: recorderConf,
    taskName: t('Brute.Stress.AutoBruteName', {
      host: recorderConf.Target || '-',
      time: new Date().toLocaleString(),
    }),
    status,
    hits: progress.hits,
  })
  recorderConf = null
  const api: any = (window as any).api
  if (!api?.TcpSend) return
  void api.TcpSend('MainGui', 'BruteRecordSave', '', '', JSON.stringify({ CommandA: 'BruteRecordSave', Data: req }))
}

/**
 * 切到「使用同一字典」时给「通用变量」补一个默认字典（2026-12-26）：沿用第一个变量已绑定的载荷源
 * （没有就退回第一个载荷源），省得②里自动新建一个空源、用户一跑就报"载荷源为空"。
 */
watch(attackMode, (mode) => {
  if (mode !== 'sharedDict' || bindings[SHARED_VAR]) return
  const first = variableNames.value[0]
  bindings[SHARED_VAR] = (first && bindings[first]) || sources.value[0]?.id || ''
})

async function startAttack() {
  // startBusy（2026-11-01 用户需求）：启动流程本身是异步的（载荷构建/压测 Start 往返），
  // 期间 running/stressRunning 仍为 false，必须靠 startBusy 挡住重复点击
  if (running.value || stressRunning.value || startBusy.value) return
  startBusy.value = true
  try {
    // 压力测试模式（2026-10-30 并入；2026-10-31 起总开关 = ②「启用压力测试」，原①下方开关已删）：
    // 「立即执行」改发压测任务（请求模板 = 当前报文，压测参数在②、成功判定在③、
    // 多节点自动分布在执行栏勾选），报告在⑤页签查看。
    if (stressConf.Enabled) {
      await startStressFlow()
      return
    }
    // 至少一个步骤有内容；每个非空步骤都要能解析（空步骤直接拒）
    const usable = steps.value.filter((s) => s.template.trim())
    if (usable.length === 0 || !steps.value.some((s) => s.template.trim())) {
      activeTab.value = 'packet'
      $alert.warning(t('common.tip'), t('Brute.Alert.NoPacket'))
      return
    }
    if (steps.value.some((s) => s.template.trim() && s.template.includes('§§'))) {
      // 写了一半的空 token（§§）：渲染不出值，提前拦下
      activeTab.value = 'packet'
      $alert.warning(t('common.tip'), t('Brute.Alert.NoVariable'))
      return
    }
    const names = variableNames.value
    if (names.length === 0) {
      activeTab.value = 'packet'
      $alert.warning(t('common.tip'), t('Brute.Alert.NoVariable'))
      return
    }
    // 2026-10-06（3.498）：UI 已移除「本机直发」选项，爆破固定在扫描节点上执行；
    // 没有选中节点（如节点列表尚未到达）时明确提示，不再静默落到本机直发。
    // 2026-10-31（用户需求）：「多节点自动分布」对普通爆破同样生效 —— 勾选时不必单选节点，
    // 由在线列表前 N 个节点分片执行（与压测同语义：自动模式忽略单选节点）。
    if (!settings.selectedNode && !(settings.multiNodeAuto && (GConfig.ScanNodeArr || []).length > 0)) {
      activeTab.value = 'packet'
      noNodeWarn()
      return
    }
    // 立即跳到④爆破列表（2026-11-01 用户需求）：大载荷构建要几秒，原实现等跑起来才切页签，
    // 期间界面毫无反馈。准备进度见底部状态条（prepText），构建失败弹窗说明。
    activeTab.value = 'list'
    syncBindings()
    await runAttackFlow(names)
  } finally {
    startBusy.value = false
  }
}

/** 生成各变量的最终载荷（载荷源 → 处理链），失败时提示并返回 null */
async function buildPayloads(names: string[]): Promise<{ raw: string[][]; final: string[][] } | null> {
  const raw: string[][] = []
  const final: string[][] = []

  // ── 使用同一字典：全部变量共用「通用变量」绑定的那一个载荷源，每一轮取同一行 ──
  //    字典只生成/处理一次（N 个变量 × 百万行字典时不做 N 倍开销），JSON 转义仍按**变量**各算各的
  // ── 按分隔符拆分（2026-12-26 从"使用同一字典"里拆出成独立模式）：字典每行按分隔符拆成 N 段，
  //    依次填入 N 个变量（如 `admin:123456` + `:` → 用户名/口令），一行发起一次请求 ──
  if (attackMode.value === 'splitDict') {
    const src = splitSource()
    if (!src) {
      $alert.warning(t('common.tip'), t('Brute.Alert.NoSource', { name: names[0] }))
      return null
    }
    const lines = generateFromSource(src)
    if (lines.length === 0) {
      $alert.warning(t('common.tip'), t('Brute.Alert.EmptySource', { name: names[0] }))
      return null
    }
    const delimiter = settings.sharedDelimiter || ':'
    const cols: string[][] = names.map(() => [])
    const rawCols: string[][] = names.map(() => [])
    try {
      for (let li = 0; li < lines.length; li++) {
        const line = lines[li]
        if (li > 0 && li % 5000 === 0) {
          prepText.value = t('Brute.Status.Preparing', { name: src.id, done: li.toLocaleString(), total: lines.length.toLocaleString() })
          await new Promise((r) => setTimeout(r, 0))
        }
        const parts = splitSharedLine(line, names.length, delimiter)
        for (let i = 0; i < names.length; i++) {
          rawCols[i].push(parts[i])
          const done = await applyProcessors(parts[i], src.process)
          // JSON 转义按**变量**（不是按源）：同一份字典拆出来的各段落在报文里的位置不同
          cols[i].push(jsonEscapeOf(names[i]) ? jsonEscapeValue(done) : done)
        }
      }
    } catch (e: any) {
      prepText.value = ''
      $alert.warning(t('common.tip'), t('Brute.Alert.ProcessError', { name: src.id, msg: e?.message || String(e) }))
      return null
    }
    prepText.value = ''
    return { raw: rawCols, final: cols }
  }

  if (attackMode.value === 'sharedDict') {
    const src = sharedSource()
    if (!src) {
      $alert.warning(t('common.tip'), t('Brute.Alert.NoSource', { name: names[0] }))
      return null
    }
    const lines = generateFromSource(src)
    if (lines.length === 0) {
      $alert.warning(t('common.tip'), t('Brute.Alert.EmptySource', { name: names[0] }))
      return null
    }
    let processed: string[] = []
    try {
      processed = []
      if (canProcessSync(src.process)) {
        for (let i = 0; i < lines.length; i++) {
          processed.push(applyProcessorsSync(lines[i], src.process) ?? lines[i])
          if (i > 0 && i % 20000 === 0) {
            prepText.value = t('Brute.Status.Preparing', { name: src.id, done: i.toLocaleString(), total: lines.length.toLocaleString() })
            await new Promise((r) => setTimeout(r, 0))
          }
        }
      } else {
        for (let i = 0; i < lines.length; i++) {
          processed.push(await applyProcessors(lines[i], src.process))
          if (i > 0 && i % 5000 === 0) {
            prepText.value = t('Brute.Status.Preparing', { name: src.id, done: i.toLocaleString(), total: lines.length.toLocaleString() })
            await new Promise((r) => setTimeout(r, 0))
          }
        }
      }
    } catch (e: any) {
      prepText.value = ''
      $alert.warning(t('common.tip'), t('Brute.Alert.ProcessError', { name: src.id, msg: e?.message || String(e) }))
      return null
    }
    prepText.value = ''
    // 每个变量一份等长数组（节点按"行行对齐"展开 → 每一轮所有变量取同一行）；
    // JSON 转义按**变量**：同一个值落在报文里位置不同，有的在 JSON 串里、有的不在
    return {
      raw: names.map(() => lines.slice()),
      final: names.map((name) => (jsonEscapeOf(name) ? processed.map((v) => jsonEscapeValue(v)) : processed.slice())),
    }
  }

  for (const name of names) {
    const src = boundSource(name)
    if (!src) {
      $alert.warning(t('common.tip'), t('Brute.Alert.NoSource', { name }))
      return null
    }
    const list = generateFromSource(src)
    if (list.length === 0) {
      $alert.warning(t('common.tip'), t('Brute.Alert.EmptySource', { name }))
      return null
    }
    let processed: string[]
    try {
      processed = []
      if (canProcessSync(src.process)) {
        // 纯同步链（前缀/后缀/替换/大小写/编码）：一口气算完，避免百万次 await 的调度开销
        for (let i = 0; i < list.length; i++) {
          processed.push(applyProcessorsSync(list[i], src.process) ?? list[i])
          if (i > 0 && i % 20000 === 0) {
            prepText.value = t('Brute.Status.Preparing', { name, done: i.toLocaleString(), total: list.length.toLocaleString() })
            await new Promise((r) => setTimeout(r, 0))
          }
        }
      } else {
        // 含 SHA / 执行 JS 等异步处理器：只能逐条 await（更频繁地让出，界面不假死）
        for (let i = 0; i < list.length; i++) {
          processed.push(await applyProcessors(list[i], src.process))
          if (i > 0 && i % 5000 === 0) {
            prepText.value = t('Brute.Status.Preparing', { name, done: i.toLocaleString(), total: list.length.toLocaleString() })
            await new Promise((r) => setTimeout(r, 0))
          }
        }
      }
    } catch (e: any) {
      prepText.value = ''
      $alert.warning(t('common.tip'), t('Brute.Alert.ProcessError', { name, msg: e?.message || String(e) }))
      return null
    }
    // JSON 转义（2026-10-08）：处理链**之后**、下发/渲染**之前**做一次 ——
    // 放在这个位置是有意的：处理链可能产出引号或反斜杠（前缀/替换/执行JS 都会），
    // 转义必须是进报文前的最后一道，否则先转义再加工，转义序列会被后续规则改坏。
    // 节点与本机两条路径都只消费 final 载荷，故只需在这一处转义（节点协议零改动）。
    if (jsonEscapeOf(name)) processed = processed.map((v) => jsonEscapeValue(v))
    raw.push(list)
    final.push(processed)
  }
  prepText.value = ''
  return { raw, final }
}

async function runAttackFlow(names: string[]) {
  // ① 载荷
  const built = await buildPayloads(names)
  if (!built) return
  const { raw, final } = built

  // ①.5 源截断提示（3.509：截断不再静默——字典行数 > 单源上限时明确告知）
  const truncated = collectTruncatedSources()
  if (truncated.length) {
    $alert.warning(t('common.tip'), truncated.join(' | '))
  }

  // ② 计划校验（sharedDict / splitDict 的载荷是 N 个等长数组 → 按"行行对齐"展开）
  // 硬顶 = 结果保留上限：超过它节点 MaxResults 与存储都装不下，必须拒绝；
  // 「建议值 50 万」是**软限制**——超过时确认后可继续（3.509：不再一刀切拦死）
  const planMode: AttackMode = usesEqualArrays() ? 'pitchfork' : attackMode.value
  const limit = effectiveMaxRows()
  const plan = buildPlan(names, final.map((a) => a.length), planMode, limit)
  if (plan.error) {
    $alert.warning(t('common.tip'), plan.error === 'tooLarge'
      ? t('Brute.Alert.TooLargeHard', { n: plan.total.toLocaleString(), max: limit.toLocaleString() })
      : t('Brute.Alert.PlanErr.' + plan.error))
    return
  }
  if (plan.total > MAX_ATTACK_TOTAL) {
    const go = await $alert.confirm(
      t('common.tip'),
      t('Brute.Alert.TooLargeWarn', { n: plan.total.toLocaleString(), max: MAX_ATTACK_TOTAL.toLocaleString() }),
      { confirmText: t('common.confirm'), cancelText: t('common.cancel') },
    )
    if (!go) return
  }

  // ③ 新建存储与上下文（模板/载荷冻结，供点行时重建报文）
  pendingStressRows = []
  if (stressFlushTimer) { clearTimeout(stressFlushTimer); stressFlushTimer = 0 }
  store.value = new BruteResultStore({ varCount: names.length, maxRows: effectiveMaxRows() })
  storeVersion.value = 0
  attackCtx.value = {
    varNames: names.slice(),
    payloads: final,
    rawPayloads: raw,
    // 链式时点行重建的是**主请求**（第一个非 once 步骤，与节点收到的 RequestTemplate 一致）；
    // 各步骤的完整请求查看走试跑
    template: mainStepTemplate(),
    urlEncode: settings.urlEncodePayload,
    // 二进制主请求（2026-10-09）：模板是 latin1 字节透明文本 + 原始字节基准，
    // 结果行重建时按「原字节 + 行级改动」还原（CRLF 与文件字节都不被改写）
    binary: mainStepBinary(),
    rawBytes: mainStepBinary() ? rawBytesOf(mainStepForWire()) : undefined,
  }
  Object.assign(progress, { total: plan.total, done: 0, success: 0, failed: 0, retried: 0, hits: 0, running: true })
  running.value = true
  paused.value = false
  stopFlag = false
  // 多节点自动分布分片计划（2026-10-31 用户需求：普通爆破同样生效 —— 勾选后把载荷组合切给
  // 在线列表前 N 个节点；压测的多节点走控制器按目标分片，不经这里）。返回 ≤1 份 = 不够分片，
  // 回落单节点。分片上下文每次开跑整体重建（上一次的残留分片 ID 自然失配）。
  const nodeArr = (GConfig.ScanNodeArr || [])
  const shards = (settings.multiNodeAuto && nodeArr.length)
    ? planBruteShards(planMode, final.map((a) => a.length), nodeArr, settings.maxNodes)
    : []
  bruteShards = new Map()
  shardBaseSeq = 0
  shardRowSeq = 0
  // 爆破测试报告采集（2026-10-30）：开跑即开始采样，结束帧后上报 BruteRecordSave
  beginBruteRecording(plan.total, shards)
  activeTab.value = 'list'

  if (shards.length > 1) {
    startOnNode(names, final, plan.total, '', shards)
    return
  }
  // 未触发分片：单节点执行。勾了自动分布但分不出多份（节点/组合太少）时退化为在线列表第一个节点
  //（3.498 起 UI 已无本机直发入口，startLocal 兜底路径保留但不可达）
  const singleNode = settings.selectedNode
    || shards[0]?.nodeUuid
    || (settings.multiNodeAuto && nodeArr.length ? (nodeArr[0]?.NodeUUID || '') : '')
  if (singleNode) {
    startOnNode(names, final, plan.total, singleNode, [])
    return
  }
  startLocal(final, raw, plan)
}

/**
 * 检查各变量绑定的载荷源是否被单源上限截断（3.509）。
 * 返回提示文案列表（空 = 无截断）。同一源只提示一次。
 */
function collectTruncatedSources(): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const name of variableNames.value) {
    const src = boundSource(name)
    if (!src || seen.has(src.id)) continue
    seen.add(src.id)
    const rawCount = rawSourceRowCount(src)
    const capped = sourceSize(src)
    if (rawCount > capped) {
      out.push(t('Brute.Alert.SourceTruncated', { name: src.id, raw: rawCount.toLocaleString(), cap: capped.toLocaleString() }))
    }
  }
  return out
}

/** 载荷源的原始行数（list/file 按文本行数；生成型无"原始"概念返回 0） */
function rawSourceRowCount(src: PayloadSource): number {
  if (src.kind === 'list') return splitLines(src.listText).length
  if (src.kind === 'file') return splitLines(src.fileText).length
  return 0
}

/** 主请求模板（节点收到的 RequestTemplate）：链式 = 第一个非 once 步骤；单包 = 唯一模板 */
function mainStepTemplate(): string {
  if (!chainEnabled(steps.value)) return templateText.value
  return mainStep()?.template || ''
}

/** 主请求对应的步骤对象（单包 = 当前编辑步骤；链式 = 主步骤）——二进制标记/原始字节都从它取 */
function mainStepForWire(): BruteStep | undefined {
  if (!chainEnabled(steps.value)) return steps.value[activeStep.value] || steps.value[0]
  return mainStep()
}

/** 主请求是否为二进制包（2026-10-09）：决定下发字段与「不跟随重定向」「不做字符集编码」 */
function mainStepBinary(): boolean {
  return !!mainStepForWire()?.binary
}

/** 组装链式步骤 wire（未启用链式返回 undefined；单包完全走旧协议） */
function buildStepWires(): HttpBruteStepWire[] | undefined {
  if (!chainEnabled(steps.value)) return undefined
  return steps.value
    .filter((s) => s.template.trim())
    .map((s) => {
      const w: HttpBruteStepWire = {
        Template: s.template,
        Once: !!s.once,
        Extractors: s.extractors.map((x) => ({ Name: x.name, From: x.from, Regex: x.regex, Group: x.group })),
        StopIfNot: s.stopIfNot.trim() || undefined,
        Judge: !!s.judge,
        // 每步独立的 http/https（3.523；旧节点忽略此字段按顶层 IsHttps 跑）
        IsHttps: !!s.isHttps,
        // 本步「真实连接地址」覆写（2026-12-03；旧节点忽略此字段，按模板 Host 头解析）
        TargetHost: normalizeConnectHost(s.targetHost || '') || undefined,
      }
      if (s.binary) {
        // 二进制步骤（2026-10-09）：字节走 base64（JSON 会把 0x80-0xFF 按 UTF-8 改写），
        // 且**不做 toCrlf** —— 整包归一化会改写请求体里的 0x0A/0x0D，上传的文件就废了。
        // Template 只是旧节点兜底/日志可读（新节点由 templateTextFor 优先取 base64）。
        w.TemplateBinary = true
        w.TemplateBase64 = bytesToBase64(binaryTemplateBytes(latin1Text(stepPacketBytes(s))))
      } else {
        w.Template = toCrlf(s.template)
      }
      return w
    })
}

/** 结果保留上限（存储层与节点侧共用同一数值，避免节点白跑） */
function effectiveMaxRows(): number {
  return Math.max(1000, Math.min(10_000_000, Math.trunc(settings.maxRows) || 2_000_000))
}

/**
 * 变量键（base）→ 模板里实际 token 整串名（3.531 函数式：`§S1.v1.int(…)§` 的整串，3.532 含管道段）。
 * 节点侧按 `§name§` **整串**查找/替换（HttpBrute.go 的 bruteVarInAnyTemplate 与各渲染点），下发
 * Vars.Name / Samples 键必须用整串名而不是 base —— 否则节点报 "variable %s not found in template"。
 * 同 base 出现多个 token 时取第一个（同一变量只应有 一种内联参数）。
 */
function wireNameOf(base: string): string {
  for (const s of steps.value) {
    for (const t of parseTokens(s.template)) {
      if (t.base === base) return t.name
    }
  }
  return base
}

/** 节点爆破：把模板 + 载荷 + 设置下发，结果由 httpBrute-push 分批回流。
 *  shards 非空（>1）= 多节点自动分布：按各分片的 cuts 切载荷数组逐节点下发（协议零改动，
 *  新旧节点都兼容）；空 = 单节点整包下发（nodeUuid 为空串时由调用方保证已解析出节点）。 */
function startOnNode(names: string[], final: string[][], total: number, nodeUuid: string, shards: BruteShardPlan[]) {
  const api: any = (window as any).api
  if (!api?.TcpSend) {
    running.value = false
    progress.running = false
    $alert.error(t('common.tip'), t('Brute.Err.NoApi'))
    return
  }
  const buildVars = (lists: string[][]): HttpBruteVarWire[] => lists.map((list, i) => {
    const name = names[i]
    // 载荷含换行只能走 JSON；否则用 \n 连接（省掉 JSON 转义开销，字典动辄几十万条）
    const hasNewline = list.some((p) => p.includes('\n'))
    return {
      // 3.531：函数式 token 的下发名 = 模板里的整串（节点按整串替换），载荷数组仍按 base 顺序对齐
      Name: wireNameOf(name),
      Format: hasNewline ? 'json' : 'lines',
      Payloads: hasNewline ? JSON.stringify(list) : list.join('\n'),
      // 3.534：DNSLog 载荷变量 → 节点发送后做 v 前缀 oracle 校验（命中行打 DNSLog 标志）
      DnslogCheck: boundSource(name)?.kind === 'dnslog',
    }
  })
  const mainBin = mainStepBinary()
  const buildSpec = (vars: HttpBruteVarWire[]): HttpBruteWire => ({
    ID: 'bf-' + Date.now().toString(36) + '-' + Math.floor(Math.random() * 1e6).toString(36),
    // 二进制主请求：RequestTemplate 只是旧节点兜底（latin1 文本），真实字节走下面的 base64
    RequestTemplate: mainBin ? mainStepTemplate() : toCrlf(mainStepTemplate()),
    TemplateBinary: mainBin || undefined,
    RequestTemplateBase64: mainBin
      ? bytesToBase64(binaryTemplateBytes(latin1Text(stepPacketBytes(mainStepForWire()))))
      : undefined,
    IsHttps: isHttps.value,
    // 2026-10-20：节点侧爆破同样走「设置 > 基础设置 > 全局出口代理」（2026-11-01 前叫安全测试代理地址）
    ProxyUrl: GConfig.proxyUrl || '',
    // 单包（非链式）「真实连接地址」覆写（2026-12-03）：链式模式各步骤走 Steps[i].TargetHost
    TargetHost: normalizeConnectHost(mainStepForWire()?.targetHost || '') || undefined,
    Vars: vars,
    // sharedDict / splitDict 已在 GUI 侧展开成 N 个等长数组，节点按"行行对齐"跑即可（节点侧零改动）
    AttackMode: usesEqualArrays() ? 'pitchfork' : attackMode.value,
    Threads: Math.max(1, Math.min(200, Math.trunc(settings.threads) || 10)),
    RetryCount: Math.max(0, Math.trunc(settings.retryCount) || 0),
    RetryPauseMs: Math.max(0, Math.trunc(settings.retryPauseMs) || 0),
    DelayMs: Math.max(0, Math.trunc(settings.delayMs) || 0),
    FollowRedirect: !!settings.followRedirect,
    UrlEncodePayload: !!settings.urlEncodePayload,
    RetryStatusCodes: settings.retryStatusCodes || '',
    RetryBodyKeywords: settings.retryBodyKeywords || '',
    Keywords: settings.keywords || '',
    KeywordUseRegex: !!settings.keywordUseRegex,
    KeywordExcludeHeaders: !!settings.keywordExcludeHeaders,
    KeywordCaseInsensitive: !!settings.keywordCaseInsensitive,
    // 每关键字一行独立选项（3.519，与 Go 侧 HttpBruteData.KeywordItems 镜像）：与 Keywords 有效行同序对齐；
    // 旧节点忽略此字段（回退上面的全局三布尔），新节点优先按行选项匹配。
    // Target（匹配位置，2026-10-30 引入的③表格列）：此前漏发导致表格设置的匹配域从未生效到节点，本并修复。
    KeywordItems: (settings.keywordItems || []).map((it) => ({
      Text: it.text, Enabled: !!it.enabled, UseRegex: !!it.useRegex,
      ExcludeHeaders: !!it.excludeHeaders, CaseInsensitive: !!it.caseInsensitive,
      Target: it.target || '',
    })),
    // 3.518 关键字匹配范围：参与匹配的步骤下标（0 起）；空 = 仅判定步（兼容旧行为）
    MatchSteps: (settings.matchSteps || []).map((n) => String(n)).join(','),
    TimeoutSec: 30,
    MaxPacketChars: PACKET_KEEP_MAX,
    MaxResults: effectiveMaxRows(),
    // 报文编码（3.504 起取全局 设置>其他设置>页面编码，本模块不再单独设置）：
    // 显式编码 → 强制生效；'Auto' → 用**本包探测到的编码**（与「数据包重放」自动识别同口径），
    // 探测不到则空串 = 节点不强制编码（响应头 charset 优先）。见 effectiveBodyCharset()。
    BodyCharset: effectiveBodyCharset(),
    // 自动计算 Content-Length（2026-12-29，右键「设置 → 自动计算 Content-Length」，默认开）：
    // 节点渲染（载荷替换）后按实际 body 长度重算 CL。只影响发送字节，不改保存的模板。
    AutoContentLength: !!settings.autoContentLen,
    // 链式步骤（3.506）：未启用链式时为 undefined，节点按旧单包协议执行
    Steps: buildStepWires(),
  })
  if (shards.length > 1) {
    // 多节点自动分布：按 cuts 切载荷数组逐节点下发；分片上下文供结果回流做 Vals/BaseID/Idx 平移
    for (const sh of shards) {
      const lists = final.map((list, vi) => list.slice(sh.cuts[vi][0], sh.cuts[vi][1]))
      const spec = buildSpec(buildVars(lists))
      bruteShards.set(spec.ID, {
        id: spec.ID, node: sh.nodeUuid, nodeName: sh.nodeName,
        offsets: sh.cuts.map((c) => c[0]), baseMap: new Map(),
      })
      void api.TcpSend('MainGui', 'httpBrute', sh.nodeUuid, '', JSON.stringify({ CommandA: 'httpBrute', Data: spec }))
    }
    attackId.value = [...bruteShards.keys()][0] || ''
  } else {
    const spec = buildSpec(buildVars(final))
    attackId.value = spec.ID
    void api.TcpSend('MainGui', 'httpBrute', nodeUuid, '', JSON.stringify({ CommandA: 'httpBrute', Data: spec }))
  }
  startNodeSilentWatchdog()
}

// ───────────────────────── 链式试跑（httpBrute-dryrun，3.506） ─────────────────────────

let dryRunTimer: any = 0

/**
 * 试跑：取每个载荷变量的第一个值作为样例，把整条步骤链在**选中的节点**上串行跑一遍
 * （与正式爆破同一套编解码/重定向/重试/提取代码），逐步回传请求/响应/提取结果。
 * ①数据包页签据此展示每步响应，用户才能决定"提取什么、条件怎么写"。
 */
function dryRun() {
  if (dryRunning.value || running.value) return
  // 单步未启用链式时也直接试跑（3.513）：临时按"单步链"下发 —— 试跑只是看样例请求/响应，
  // 不该要求用户先勾判定步/提取器才能用；正式执行仍走 buildStepWires 的 undefined 路径不受影响
  let stepWires = buildStepWires()
  if (!stepWires) {
    const only = steps.value[0]
    if (!only || !only.template.trim()) {
      activeTab.value = 'packet'
      $alert.warning(t('common.tip'), t('Brute.Alert.NoPacket'))
      return
    }
    stepWires = [{
      Template: only.binary ? only.template : toCrlf(only.template),
      TemplateBinary: only.binary || undefined,
      TemplateBase64: only.binary ? bytesToBase64(binaryTemplateBytes(latin1Text(stepPacketBytes(only)))) : undefined,
      Once: !!only.once,
      Extractors: only.extractors.map((x) => ({ Name: x.name, From: x.from, Regex: x.regex, Group: x.group })),
      StopIfNot: only.stopIfNot.trim() || undefined,
      Judge: !!only.judge,
      TargetHost: normalizeConnectHost(only.targetHost || '') || undefined,
    }]
  }
  if (stepWires.length === 0) {
    $alert.warning(t('common.tip'), t('Brute.Step.DryRunNeedChain'))
    return
  }
  if (!settings.selectedNode) {
    activeTab.value = 'packet'
    noNodeWarn()
    return
  }
  const api: any = (window as any).api
  if (!api?.TcpSend) {
    $alert.error(t('common.tip'), t('Brute.Err.NoApi'))
    return
  }
  // 样例值：每个载荷变量取第一个处理后的载荷（量小，现场生成可接受）
  const samples: Record<string, string> = {}
  for (const name of variableNames.value) {
    const src = boundSource(name)
    if (!src) continue
    try {
      const first = generateFromSource(src)[0]
      // 3.531：键用模板整串名（节点按 §整串§ 替换），值同 startOnNode 的 Vars 口径；
      // JSON 转义的变量在试跑样例上也要转义，否则试跑出来的请求体是坏的，用户会以为功能没生效
      const val = first === undefined ? '' : String(first)
      samples[wireNameOf(name)] = jsonEscapeOf(name) ? jsonEscapeValue(val) : val
    } catch { samples[wireNameOf(name)] = '' }
  }
  const spec: HttpBruteDryRunWire = {
    ID: 'bfrun-' + Date.now().toString(36) + '-' + Math.floor(Math.random() * 1e6).toString(36),
    IsHttps: isHttps.value,
    // 试跑与正式爆破走同一代理设置（2026-10-20）
    ProxyUrl: GConfig.proxyUrl || '',
    Steps: stepWires,
    Samples: samples,
    FollowRedirect: !!settings.followRedirect,
    UrlEncodePayload: !!settings.urlEncodePayload,
    TimeoutSec: 30,
    BodyCharset: effectiveBodyCharset(),
    // 试跑与正式爆破同口径（2026-12-29）：自动计算 Content-Length
    AutoContentLength: !!settings.autoContentLen,
  }
  dryRunId.value = spec.ID
  dryRunning.value = true
  dryRunSteps.value = []
  activeTab.value = 'packet'
  void api.TcpSend('MainGui', 'httpBrute-dryrun', settings.selectedNode, '', JSON.stringify({ CommandA: 'httpBrute-dryrun', Data: spec }))
  // 看门狗：节点无响应（掉线/不支持指令）时 12s 复位，避免按钮永远转圈
  if (dryRunTimer) clearTimeout(dryRunTimer)
  dryRunTimer = window.setTimeout(() => {
    dryRunTimer = 0
    if (!dryRunning.value) return
    dryRunning.value = false
    $alert.warning(t('common.tip'), t('Brute.Alert.NodeSilent', { sec: 12 }))
  }, 12000)
}

/**
 * netErrorHint 给错误弹窗正文追加「使用的出口代理 + 切换 HTTP/HTTPS 建议」两行（2026-11-01）。
 * 代理取全局出口代理快照（GetSetConfig，控制器转发时也会按它权威注入），
 * 让用户失败时能直接看到"走了哪个代理 / 是不是直连"以及下一步怎么办。
 */
function netErrorHint(headline: string): string {
  return [
    headline,
    GConfig.proxyUrl ? t('common.NetErr.Proxy', { proxy: GConfig.proxyUrl }) : t('common.NetErr.ProxyDirect'),
    t('common.NetErr.Suggest'),
  ].join('\n')
}

function finishDryRun(res: HttpBruteDryRunResultWire) {
  if (dryRunTimer) { clearTimeout(dryRunTimer); dryRunTimer = 0 }
  dryRunning.value = false
  if (res.ID !== dryRunId.value) return
  dryRunSteps.value = res.Steps || []
  activeStep.value = 0
  if (res.Error) {
    $alert.warning(t('common.tip'), netErrorHint(t('Brute.Step.DryRunError', { msg: res.Error })))
  }
}

/**
 * 「节点无响应」看门狗（2026-10-05 在线联调新增）。
 *
 * 由来：真机上把攻击发给一台**不支持该指令的节点**（或已掉线的节点）时，
 * 帧既没回成功也没回报错 —— 界面就永远停在"运行中 0/N"，用户只看到"点了开始没反应"。
 * 这里在启动后盯着"有没有任何回帧"：超过 NODE_SILENT_MS 仍一帧未回，就明确提示并复位运行态，
 * 让用户能换一个节点重试。
 */
const NODE_SILENT_MS = 12000
let silenceTimer = 0
function clearSilenceTimer() {
  if (silenceTimer) { clearTimeout(silenceTimer); silenceTimer = 0 }
}
function startNodeSilentWatchdog() {
  clearSilenceTimer()
  const at = attackId.value
  silenceTimer = window.setTimeout(() => {
    silenceTimer = 0
    // 期间只要回过任何一帧（哪怕只是空的状态帧），lastFrameAt 就会被刷新
    if (!running.value || attackId.value !== at) return
    running.value = false
    progress.running = false
    paused.value = false
    try {
      const api: any = (window as any).api
      if (api?.TcpSend && attackId.value) {
        // 多节点分布：逐分片节点补发停止（此前这里误把 {ID} 对象当节点 UUID 传入，停止从未真正下发，顺带修复）
        if (bruteShards.size) {
          for (const s of bruteShards.values()) {
            void api.TcpSend('MainGui', 'httpBrute-stop', s.node, '', JSON.stringify({ CommandA: 'httpBrute-stop', Data: { ID: s.id } }))
          }
        } else {
          void api.TcpSend('MainGui', 'httpBrute-stop', settings.selectedNode, '', JSON.stringify({ CommandA: 'httpBrute-stop', Data: { ID: attackId.value } }))
        }
      }
    } catch { /* 提示为主，停不停得掉不影响结论 */ }
    $alert.warning(t('common.tip'), t('Brute.Alert.NodeSilent', { sec: Math.round(NODE_SILENT_MS / 1000) }))
  }, NODE_SILENT_MS)
}

/** 本机直发（兜底）：同一套存储 + 同一套差异编码，界面与节点模式一致 */
function startLocal(final: string[][], raw: string[][], plan: ReturnType<typeof buildPlan>) {
  const st = store.value
  const ctx = attackCtx.value
  if (!st || !ctx) return
  const encoder = new PacketEncoder(st)
  const keywordsAtStart = settings.keywords

  void runAttack({
    plan,
    sources: final,
    rawSources: raw,
    settings,
    // 二进制主请求（2026-10-09）：render 返回的文本是 **latin1 字节透明** 口径，
    // 由 sendLocalRequest 按 latin1 转字节；且引擎侧不跟随重定向（见 requestBinary）。
    requestBinary: !!ctx.binary,
    render: (values, redirectUrl) => {
      const map: Record<string, string> = {}
      ctx.varNames.forEach((n, i) => { map[n] = values[i] ?? '' })
      const { text } = renderTemplate(ctx.template, map, ctx.urlEncode)
      if (ctx.binary) {
        // 载荷替换后的文本落回原始字节（CRLF/文件字节逐字节保留），再以 latin1 文本交给发送层
        return latin1Text(reconstructPacketBytes(ctx.rawBytes || new Uint8Array(0), text))
      }
      const crlf = toCrlf(text)
      return redirectUrl ? buildRedirectRequest(crlf, redirectUrl, 302) : crlf
    },
    // 硬超时：本机 IPC 卡住时不至于把 worker 全部占满（超时按网络错误走重试）
    // 第 4 参 = 主步骤的「真实连接地址」覆写（2026-12-03；空 = 按报文 Host 头解析）
    send: (req) => withTimeout(
      sendLocalRequest(req, isHttps.value, GConfig.proxyUrl || '', mainStepForWire()?.targetHost || ''),
      LOCAL_SEND_TIMEOUT_MS,
      () => ({ ok: false, statusCode: 0, statusLine: '', rawHeaders: '', bodyText: '', responseText: '', error: 'send timeout' }),
    ),
    shouldStop: () => stopFlag,
    shouldPause: () => paused.value && !stopFlag,
    callbacks: {
      onResult: (r) => {
        // 失败行没有响应文本可编码：显式标 -1，避免被当成"与基线一致"（与节点侧同一口径）
        const enc = r.error ? { baseId: -1, packet: '' } : encoder.encode(r.responseText)
        const hits = matchHitIndices(r.matchedKeywords, keywordsAtStart)
        let flags = 0
        if (r.error) flags |= ROW_FLAG_ERROR
        if (r.redirectChain.length) flags |= ROW_FLAG_REDIRECT
        if (r.retryMatched) flags |= ROW_FLAG_RETRY_MATCHED
        if (r.responseText.length >= PACKET_KEEP_MAX) flags |= ROW_FLAG_TRUNCATED
        const row: CompactRow = {
          index: r.index,
          vals: r.valIndices,
          status: r.error ? 0 : r.statusCode,
          length: r.length,
          timeMs: r.elapsedMs,
          retries: r.retries,
          flags,
          baseId: enc.baseId,
          packet: enc.packet,
          err: r.error || '',
          hits,
        }
        st.push(row)
        // 报告采集（2026-10-30）：本机直发兜底路径同样逐行采样
        recorder?.onRow({
          status: r.error ? 0 : r.statusCode,
          length: r.length,
          timeMs: r.elapsedMs,
          retries: r.retries,
          err: r.error || '',
          successMark: hits.some((h) => recorderMarkSuccess.has(h)),
        })
      },
      onProgress: (p) => { Object.assign(progress, p) },
      onDone: (p) => {
        Object.assign(progress, p)
        running.value = false
        storeVersion.value++
        finishBruteRecord(stopFlag ? 5 : 3)
      },
    },
  }).catch((e: any) => {
    console.warn('[BruteForce] 攻击异常:', e?.message || e)
    running.value = false
    progress.running = false
    $alert.error(t('common.tip'), t('Brute.Alert.RunError', { msg: e?.message || String(e) }))
  })

  // 本地模式没有批量推送：**定时**节流刷新虚表。
  // 实测教训：这里原先是 requestAnimationFrame 自递归，页面被后台节流（rAF 不触发）时
  // 刷新停止、且 rAF 与引擎的微任务链互相挤压，会出现"进度卡死但状态还在爆破中"；
  // 改成固定间隔的定时器后，既与可见性解耦，也不会拖住引擎。
  const refreshTimer = setInterval(() => {
    if (!running.value) { clearInterval(refreshTimer); return }
    storeVersion.value++
  }, 250)
}

/** 命中关键字文本 → 下标（与节点/存储同一口径：过滤后的关键字列表） */
function matchHitIndices(hits: string[], keywords: string): number[] {
  if (!hits || hits.length === 0) return []
  const list = keywords.split(/\r?\n/).map((s) => s.trim()).filter((s) => s.length > 0 && !s.startsWith('#'))
  return hits.map((h) => list.indexOf(h)).filter((i) => i >= 0)
}

function stopAttack() {
  // 压力测试模式：停止走控制器指令（StressTaskStop），任务在⑤页签里收尾出报告
  if (stressRunning.value && stressTaskId.value) {
    stressRunning.value = false
    stressPaused.value = false
    void stopStress(stressTaskId.value)
    return
  }
  if (!running.value) return
  paused.value = false
  if (attackId.value) {
    // 节点模式：下发停止指令后等结束帧；3 秒没等到就本地收尾（避免界面卡在"爆破中"）
    const api: any = (window as any).api
    // 注意：这里只对 api 用可选链，**方法本身不能加**（`api?.TcpSend?.(…)` 那种写法
    // 会让 tests/guiTcpChannel 护栏认不出这条转发指令，进而把白名单条目当成死条目报错）。
    if (bruteShards.size) {
      // 多节点自动分布：每个分片节点各发一份停止，全部分片的结束帧到齐后统一收尾
      for (const s of bruteShards.values()) {
        void api?.TcpSend('MainGui', 'httpBrute-stop', s.node, '',
          JSON.stringify({ CommandA: 'httpBrute-stop', Data: { ID: s.id } }))
      }
    } else {
      void api?.TcpSend('MainGui', 'httpBrute-stop', settings.selectedNode, '',
        JSON.stringify({ CommandA: 'httpBrute-stop', Data: { ID: attackId.value } }))
    }
    if (stopTimer) clearTimeout(stopTimer)
    stopTimer = setTimeout(() => {
      if (!running.value) return
      running.value = false
      progress.running = false
      clearSilenceTimer()
      // 结束帧迟迟没来：按"用户停止"上报最终报告（结束帧后来也不重复上报——采集器已置空）
      finishBruteRecord(5)
      // 同"结束帧"处理：保留 attackId/分片表，让在途/晚到的结果还能落库
    }, 3000)
    return
  }
  stopFlag = true
}

/**
 * 暂停/继续：节点模式下发 `httpBrute-pause`（{ID, Paused}），本机模式靠引擎的 shouldPause 让位。
 * 语义一致：**不再发起新请求**，在途请求返回后停住；恢复后从当前进度继续（不会重跑已完成的组合）。
 */
function togglePause() {
  // 压力测试模式：暂停/恢复走控制器指令（StressTaskPause）
  if (stressRunning.value && stressTaskId.value) {
    stressPaused.value = !stressPaused.value
    void pauseStress(stressTaskId.value, stressPaused.value)
    return
  }
  if (!running.value) return
  const next = !paused.value
  paused.value = next
  if (attackId.value) {
    const api: any = (window as any).api
    if (bruteShards.size) {
      // 多节点自动分布：对每个分片节点同步暂停/继续（语义与单节点一致：不发新请求，在途请求返回后停住）
      for (const s of bruteShards.values()) {
        void api?.TcpSend('MainGui', 'httpBrute-pause', s.node, '',
          JSON.stringify({ CommandA: 'httpBrute-pause', Data: { ID: s.id, Paused: next } }))
      }
    } else {
      void api?.TcpSend('MainGui', 'httpBrute-pause', settings.selectedNode, '',
        JSON.stringify({ CommandA: 'httpBrute-pause', Data: { ID: attackId.value, Paused: next } }))
    }
  }
}

/**
 * 导入结果（结果页签的「导入结果」按钮）：**整体替换**当前结果视图。
 * 导入的行数与关键词随文件走（命中关键字在导入侧按"文本槽位"重建），
 * 它们替换掉当前设置里的关键字列表用于高亮/显示。
 */
function onResultsImported(payload: {
  store: BruteResultStore
  ctx: AttackCtx
  rows: number
  skipped: number
  keywords: string
}) {
  if (running.value) return
  store.value = payload.store
  attackCtx.value = payload.ctx
  if (payload.keywords) {
    settings.keywords = payload.keywords
    // 导入的 jsonl 只带关键字文本（无逐行选项），按中性默认重建 items（全部启用 + 文本匹配 + 排除协议头）
    settings.keywordItems = keywordTextToItems(payload.keywords)
  }
  storeVersion.value++
  Object.assign(progress, {
    total: payload.rows, done: payload.rows, success: 0, failed: 0, retried: 0, hits: 0, running: false,
  })
  activeTab.value = 'list'
}

function clearResults() {
  if (running.value) return
  // 压测会话：清空本地结果的同时释放控制器行池（2026-11-02；多 GUI 实例各清各的 TaskIde）
  if (stressTaskId.value) {
    void dropStressRows(stressTaskId.value)
    stopStressRowSync()
    stressRowOffset = 0
  }
  if (store.value) store.value.clear()
  storeVersion.value++
  attackCtx.value = null
  Object.assign(progress, { total: 0, done: 0, success: 0, failed: 0, retried: 0, hits: 0, running: false })
}

// ───────────────────────── 生命周期 ─────────────────────────

let unsubscribeTcp: any = null
let unsubscribeStressRows: any = null
let unsubscribeStressPush: any = null

onMounted(async () => {
  unsubscribeTcp = tcpBus.on('BruteForce', onTcpData, false)
  // 压测实时回填④爆破列表（2026-10-31 晚）：结果行 + 聚合进度两条推送都按 TaskIde 过滤
  unsubscribeStressRows = onStressRows(handleStressRowsPush)
  unsubscribeStressPush = onStressPush(handleStressLivePush)
  // 3.538：eventBus『newTask:sendToBrute』改由 App.vue 统一接收并仲裁（多实例广播问题），
  // 本模块只暴露 acceptBrutePacket 供 App 调用；动态实例的初始载荷走 initialPacket prop。
  if (props.initialPacket) acceptBrutePacket(props.initialPacket)
  await loadConfig()
  if (sources.value.length === 0) addSource('list')
  syncBindings()
  // 节点列表自愈（3.524）：控制器只在握手时推一次 GetSetConfig，节点后上线不推送；
  // 挂载与进入数据包页签时主动拉，列表为空时持续轮询（见 refreshNodeListOnActive）
  refreshNodeListOnActive()
})

// 模块页签被切换到可见 / 内部切到数据包页签：刷新一次节点列表（顺带刷新在线状态）
watch(() => [props.active, activeTab.value] as const, ([on, tab], [prevOn, prevTab]) => {
  // 压力测试页签同样依赖在线节点列表（2026-10-30）：进入⑤页签时也刷新一次。
  if (on && (tab === 'packet' || tab === 'stress') && (!prevOn || prevTab !== tab)) refreshNodeListOnActive()
})

onUnmounted(() => {
  if (stressFlushTimer) { clearTimeout(stressFlushTimer); stressFlushTimer = 0 }
  stopStressRowSync()
  pendingStressRows = []
  stopFlag = true
  if (stopTimer) clearTimeout(stopTimer)
  if (dryRunTimer) clearTimeout(dryRunTimer)
  stopNodePoll()
  if (unsubscribeTcp) unsubscribeTcp()
  if (unsubscribeStressRows) unsubscribeStressRows()
  if (unsubscribeStressPush) unsubscribeStressPush()
})

/** base64 → 字节（跨模块注入报文时还原原始字节用） */
function b64ToBytes(b64: string): Uint8Array {
  if (!b64) return new Uint8Array(0)
  try {
    const bin = atob(b64)
    const out = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
    return out
  } catch {
    return new Uint8Array(0)
  }
}

/** 供外部（其他模块「发送到爆破列表」）注入报文：整链替换为单步骤（新任务语义）。
 *  targetHost 非空 = 载荷带来的「真实连接地址」（Domain/targetHost，可能 ≠ 报文 Host 头），
 *  随步骤保存并在标签上初始化显示（2026-12-03）。 */
function loadPacket(requestText: string, https = false, binary = false, bytes?: Uint8Array, targetHost = '') {
  const step = defaultStep(nextId('s'), toLf(requestText))
  step.binary = !!binary
  step.targetHost = normalizeConnectHost(targetHost || '') || undefined
  if (binary && bytes && bytes.length) stepRawBytes.set(step.id, bytes)
  steps.value = [step]
  activeStep.value = 0
  isHttps.value = https
  activeTab.value = 'packet'
  pruneRawBytes()
}

// ───────────────── 「发送到爆破列表」载荷解析（2026-10-09 编码链升级） ─────────────────
//
// 装载统一走**共享报文编码链**（`utils/packetCharset.ts`，与「新建Web任务 > 拦截数据包」
// 「数据包重放」同一份）：
//   · 二进制包（Content-Type 为图片/压缩流，或字节含 NUL / 控制字符密集）→
//     **latin1 字节透明**（1 字符 = 1 字节，编辑后逐字节还原），并记下原始字节；
//   · 文本包 → 按 `设置 > 基础设置 > 页面编码` 解码；该设置选 `Auto` 时与「数据包重放」
//     同一口径**自动识别**（协议头 charset > HTML meta > 域名缓存 > 主进程探测）。
//
// 拆成"同步判定 + 异步升级"两步的原因：App.vue 的落点仲裁（静态实例吸收 / 新建动态实例）
// 依赖 `acceptBrutePacket` 的**同步**返回值，不能变成 Promise。而
//   · "是不是二进制""原始字节是什么" = 纯同步（looksBinary 是纯函数、字节来自 rawBase64）；
//   · "按探测编码解码后的漂亮文本" 才需要走主进程（异步）。
// 于是上线要用的事实同步定好，只有展示文本稍后升级，仲裁契约零改动。

/** 载荷解析结果（字节是唯一真实数据） */
interface BrutePacketInfo {
  /** 原始字节（无字节通道时为空数组） */
  bytes: Uint8Array
  /** 原始 base64（异步解码升级用；空 = 无字节通道） */
  b64: string
  /** 同步兜底展示文本：二进制 = latin1 直显；文本包 = latin1 原始（稍后升级为按编码解码） */
  text: string
  /** 是否二进制包 */
  binary: boolean
  /** 本包本侧显式编码（随载荷带来的 RequestCharset；'Auto' 表示跟随自动链） */
  charset?: string
}

/**
 * 载荷 → 原始字节 + 同步兜底文本 + 二进制标记（三形态同 3.538 口径，逐字不变）。
 */
function brutePacketInfo(incoming: any): BrutePacketInfo {
  let bytes = new Uint8Array(0)
  let b64 = typeof incoming?.rawBase64 === 'string' ? String(incoming.rawBase64) : ''
  if (b64) bytes = b64ToBytes(b64)
  if (bytes.length === 0 && incoming?.RequestHeadersRaw) {
    try {
      bytes = buildRawHttpRequest(normalizeReplayPacket(incoming))
      b64 = bytesToBase64(bytes)
    } catch { /* 行字段不完整则放弃该形态 */ }
  }
  // 本包本侧显式编码（2026-11-25）：扫描URL 的编码胶囊选择随载荷带过来（RequestCharset）。
  // 优先级高于全局「设置>页面编码」，并且覆盖二进制判定 —— 否则"扫描URL 里改好了、发到爆破又乱码"。
  const localCharset: string = String(incoming?.RequestCharset || incoming?.requestCharset || 'Auto')
  if (bytes.length > 0) {
    const raw = latin1Text(bytes)
    const forceText = !!charsetForTextDecode(localCharset)
    const binary = isBinaryCharset(localCharset) || (!forceText && looksBinary(bytes, splitHeaderText(raw)))
    if (binary) {
      // 二进制 = latin1 直显（LF 归一化，与编辑器口径一致）
      return { bytes, b64, text: toLf(raw), binary }
    }
    // 文本包：同步按「本包本侧显式编码 > 设置 > 页面编码」解码（与扫描URL/重放/拦截同一口径）。
    // 旧实现先给 latin1 原始文本，靠异步 upgrade 再换——页面编码为 UTF-8 时也会先闪一屏乱码，
    // 且异步升级失败（Worker 不可用/无字节通道）时永久乱码。
    const host = parseRequestTarget(raw).host || ''
    const decoded = b64 ? decodePacketTextSync(b64, { host, side: 'request', charset: localCharset }) : ''
    return { bytes, b64, text: toLf(decoded || raw), binary: false, charset: localCharset }
  }
  const fallback = typeof incoming?.requestText === 'string' ? incoming.requestText : ''
  return { bytes, b64: '', text: fallback, binary: false }
}

/**
 * 异步把展示文本升级成「按页面编码解码」的版本（仅文本包；二进制包本就是 latin1 直显）。
 * 顺带记录探测到的编码 —— `页面编码 = Auto` 时它就是下发的 `BodyCharset`（字节闭环）。
 */
async function upgradePacketText(info: BrutePacketInfo, stepId: string) {
  if (info.binary || !info.b64) return
  try {
    const host = parseRequestTarget(info.text).host || ''
    // host 传入后与其它高亮框共用域名编码表：载荷无 charset 声明时按同域名编码解码。
    const r = await decodePacketInWorker(info.b64, { encoding: pageEncoding.value, charset: info.charset, host, side: 'request' })
    const s = steps.value.find((x) => x.id === stepId)
    if (!s) return
    s.detectedCharset = r.charset
    if (r.binary) {
      // 共享链的解码阶段才判定为二进制（同步 looksBinary 没抓到）→ 补记字节与标记
      s.binary = true
      stepRawBytes.set(stepId, info.bytes)
    }
    const next = toLf(r.text || '')
    if (next && next !== s.template) s.template = next
    if (next) stepDecodedText.set(stepId, next)
  } catch { /* 探测失败：保留同步兜底文本，不影响上线 */ }
}

// 2026-11-11：设置 > 基础设置 > 页面编码变更 → 未编辑的文本步骤按新编码重解。
// （重放/拦截/扫描URL 都有同样的 watch；爆破模板是可编辑文本，已编辑的步骤不覆盖。）
watch(pageEncoding, () => {
  for (const s of steps.value) {
    const b64 = stepPacketB64.get(s.id)
    if (!b64 || s.binary) continue
    if (String(s.template || '') !== String(stepDecodedText.get(s.id) || '')) continue
    const host = parseRequestTarget(s.template || '').host || ''
    const decoded = decodePacketTextSync(b64, { host, side: 'request' })
    const next = toLf(decoded || s.template || '')
    if (!next) continue
    s.template = next
    stepDecodedText.set(s.id, next)
  }
})

/**
 * 下发用的 `BodyCharset`（节点据此编码请求体 / 解码响应体）。
 *   · 页面编码为具体编码（非 Auto）→ 直接用它（用户显式指定优先级最高）；
 *   · `Auto` → 用主步骤装载时**实际探测到**的编码（与「数据包重放」自动识别同口径）；
 *     探测不到 / 探测成 AUTO → 空串（节点不强制编码，按原样/UTF-8）。
 * 二进制步骤由节点侧强制忽略该字段（报文已是原始字节，再编码一次只会破坏文件）。
 */
function effectiveBodyCharset(): string {
  // 本包本侧显式编码（随载荷带来的 RequestCharset）优先（2026-11-25）：
  // 用户在扫描URL/重放的编码胶囊上选过的值，就是"这段报文该按什么编码发给节点"的答案。
  const local = String((mainStepForWire() as any)?.packetCharset || '')
  const localText = charsetForTextDecode(local)
  if (localText) return /^utf-?8$/i.test(localText) ? 'UTF-8' : localText
  const pe = pageEncoding.value
  if (pe && pe !== 'Auto' && pe !== 'auto') return pe
  const cs = String(mainStepForWire()?.detectedCharset || '')
  if (!cs || cs === 'AUTO' || cs === 'auto') return ''
  return /^utf-?8$/i.test(cs) ? 'UTF-8' : cs
}

/** 清掉已被删除步骤的原始字节（长会话里避免残留大对象） */
function pruneRawBytes() {
  if (stepRawBytes.size === 0 && stepPacketB64.size === 0 && stepDecodedText.size === 0) return
  const alive = new Set(steps.value.map((s) => s.id))
  for (const id of Array.from(stepRawBytes.keys())) {
    if (!alive.has(id)) stepRawBytes.delete(id)
  }
  for (const id of Array.from(stepPacketB64.keys())) {
    if (!alive.has(id)) stepPacketB64.delete(id)
  }
  for (const id of Array.from(stepDecodedText.keys())) {
    if (!alive.has(id)) stepDecodedText.delete(id)
  }
}

/** 载荷 isHttps：来源给了就用；否则看 TLS/Proto 字段（流量行口径），再兜报文解析（3.523） */
function brutePacketIsHttps(incoming: any, text: string): boolean {
  if (typeof incoming.isHttps === 'boolean') return incoming.isHttps
  if (/https/i.test(String(incoming.TLS || incoming.Proto || ''))) return true
  return parseRequestTarget(text).isHttps
}

/**
 * 出厂示例模板（defaultStep 的占位内容，3.538 真机验证发现）：新会话的步骤①自带
 * 「GET / HTTP/1.1 / Host: example.com / Connection: close」示例，直接 trim() 判空会把
 * 全新实例误判为"已有内容"→ 每次发送都新建动态实例、静态实例永远吸收不到。
 * 故下列判定把**未改动的示例占位**视同为空；模板一旦不等于占位（用户编辑过、载入示例、
 * 或发送过报文）或配了提取器/once/判定/中止条件，即视为"有真实内容"。
 */
const PLACEHOLDER_TEMPLATE = defaultStep('__placeholder__').template.trim()

/** 步骤是否"有真实内容"（用于「发送到爆破列表」的吸收判定；示例占位不算） */
function stepHasContent(s?: BruteStep): boolean {
  if (!s) return false
  const t = String(s.template || '').trim()
  if (!t) return false
  if (t !== PLACEHOLDER_TEMPLATE) return true
  return !!(s.extractors?.length || s.once || s.judge || (s.stopIfNot || '').trim())
}

/**
 * 「发送到爆破列表」仲裁入口（3.538）：App.vue 统一接收 eventBus『newTask:sendToBrute』后调用
 * （本模块**不再自听** eventBus —— 多实例后事件是广播，收不收、落到哪个实例由 App 仲裁）。
 * 步骤①已有**真实**内容 → 返回 false（App 转投空实例或新建动态爆破页签）；为空 → 吸收并返回 true。
 * 动态实例挂载时也用它吸收 initialPacket prop。
 */
function acceptBrutePacket(incoming: any): boolean {
  if (!incoming || typeof incoming !== 'object') return false
  if (stepHasContent(steps.value[0])) return false
  const info = brutePacketInfo(incoming)
  if (!info.text.trim()) return false
  // 真实连接地址（2026-12-03）：载荷 Domain/targetHost 可能 ≠ 报文 Host 头（扫描URL 等），
  // 它才是"实际 TCP 连接地址"，随步骤保存供标签显示/节点下发
  loadPacket(info.text, brutePacketIsHttps(incoming, info.text), info.binary, info.bytes,
    String(incoming.Domain || incoming.targetHost || ''))
  // 展示文本的"编码升级"是异步的（探测要走主进程）；上线的字节/二进制标记已同步定好
  const id = steps.value[0]?.id
  if (id) {
    // 本包本侧显式编码落到步骤上（2026-11-25）：展示重解 + 下发 BodyCharset 都以它为准
    const step0 = steps.value[0]
    if (step0) step0.packetCharset = info.charset || 'Auto'
    if (info.b64 && !info.binary) {
      stepPacketB64.set(id, info.b64)
      stepDecodedText.set(id, String(steps.value[0]?.template || ''))
    }
    void upgradePacketText(info, id)
  }
  return true
}

defineExpose({ loadPacket, acceptBrutePacket, openStressTab })
</script>

<style src="@/components/css/BruteForce/BruteForceModule.css" scoped></style>
