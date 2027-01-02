<!--
  SendTab.vue —— 指令发送页签（TCP 数据监控器）
    · 等价宿主 window.api.TcpSend 的五段参数：一~四级指令 + body 文本（tss.tcp.send）；
    · **发送来源**（2026-09-28 新增）：可选「从哪一端发出」——GUI 节点（本机）/ 控制器 /
      扫描节点 / AiAgent。GUI 只被允许发 MainGui（或通用转发通道 ProcessedTraffic），
      跨越到控制器/节点时由控制器按三级指令转发（dispatch/GuiRelay.go 的白名单指令），
      因此本页按来源自动填好一级/三级指令，并把不在白名单的二级指令直接告警；
    · JSON 数据格式化 / 压缩 / 校验；常用示例一键填充；
    · 布局（2026-09-28 UI 重布局）：来源 + 一~四级指令 + 常用示例全部挤在同一行铺满宽度
      （flex nowrap 均分），JSON 数据域吃满剩余高度，控件不再换行、不再留大片空白；
      长文字提示统一走气球（TipBubble），只有"当前选择有后果"时用一条单行提示说明；
    · 发出的帧会出现在「实时捕获」（监控器自身也在监控范围内），发送后自动切到该来源
      对应的页签并绿色高亮该帧。
-->
<template>
  <section class="acm-card">
    <div class="acm-card-head">
      <span class="acm-card-title">{{ t.sendTitle }}</span>
      <span class="acm-spacer"></span>
      <TipBubble :content="t.sendWarn" />
    </div>
    <div class="acm-card-body acm-send-body">
      <!-- 一行铺满（2026-09-28 UI 重布局）：发送来源 / 一级指令 / 二级指令 / 三级指令 / 四级指令 / 常用示例
           全部排在同一行（flex nowrap + 均分宽度），不再 wrap 成多行；长文字提示一律走气球（TipBubble）。 -->
      <div class="acm-grid">
        <div class="acm-field">
          <label class="acm-label-row"><span>{{ t.sendSource }}</span><TipBubble :content="t.sendSourceTip" /></label>
          <select class="acm-input" v-model="source" @change="applySource">
            <option value="gui">{{ t.srcGui }}</option>
            <option value="ctl">{{ t.srcCtl }}</option>
            <option value="scan">{{ t.srcScan }}</option>
            <option value="aiagent">{{ t.srcAi }}</option>
          </select>
        </div>
        <div class="acm-field">
          <label class="acm-label-row"><span>{{ t.sendC1 }}</span><TipBubble :content="t.sendC1Tip" /></label>
          <select class="acm-input" v-model="c1">
            <option value="MainGui">MainGui</option>
            <option value="ProcessedTraffic">ProcessedTraffic</option>
            <option value="custom">{{ t.presetEmpty }}</option>
          </select>
          <input v-if="c1 === 'custom'" class="acm-input acm-field-sub" v-model.trim="c1Custom" placeholder="cmd1" />
        </div>
        <div class="acm-field">
          <label class="acm-label-row"><span>{{ t.sendC2 }}</span><TipBubble :content="t.sendC2Tip" /></label>
          <input class="acm-input" v-model.trim="c2" placeholder="GetTaskList / excCommand / …" />
        </div>
        <div class="acm-field">
          <label class="acm-label-row"><span>{{ t.sendC3 }}</span><TipBubble :content="t.sendC3Tip" /></label>
          <!-- 2026-09-27：原生 datalist 的下拉在 Electron 里位置错乱且鼠标一靠近就失焦消失，
               改为自绘下拉面板（锚定输入框下方，mousedown.prevent 防失焦） -->
          <div class="acm-combo">
            <input class="acm-input" v-model.trim="c3" autocomplete="off"
                   :placeholder="t.sendC3Ph" @focus="comboOpen = true" @input="comboOpen = true" @keydown.esc="comboOpen = false" />
            <div v-if="comboOpen && comboItems.length" class="acm-combo-list">
              <div v-for="n in comboItems" :key="n" class="acm-combo-item"
                   :title="n" @mousedown.prevent="pickCombo(n)">{{ n }}</div>
            </div>
          </div>
        </div>
        <div class="acm-field">
          <label class="acm-label-row"><span>{{ t.sendC4 }}</span><TipBubble :content="t.sendC4Tip" /></label>
          <input class="acm-input" v-model.trim="c4" placeholder="—" />
        </div>
        <div class="acm-field acm-field--preset">
          <label class="acm-label-row"><span>{{ t.sendPreset }}</span></label>
          <select class="acm-input" v-model="presetKey" @change="applyPreset">
            <option value="">{{ t.presetEmpty }}</option>
            <option v-for="p in PRESETS" :key="p.key" :value="p.key">{{ p.label }}</option>
          </select>
        </div>
      </div>
      <!-- 只在"当前选择有后果"时用一行文字说清楚（跨端转发 / 控制器本地处理 / 不在白名单的告警）；
           常态说明改为 sendSourceTip 气球。单行省略，悬停可看全文（title）。 -->
      <div v-if="sourceNote" class="acm-note-inline" :class="{ err: !!srcWarn }" :title="sourceNote">{{ sourceNote }}</div>

      <div class="acm-field acm-field--full">
        <label class="acm-label-row">
          <span>{{ t.sendPayload }}</span>
          <TipBubble :content="t.sendPayloadTip" />
          <span class="acm-spacer"></span>
          <span class="acm-json-state" :class="{ ok: jsonOk, err: payload.trim() !== '' && !jsonOk }">
            {{ payload.trim() === '' ? '' : (jsonOk ? 'JSON ✓' : 'JSON ✗') }}
          </span>
        </label>
        <textarea class="acm-textarea acm-payload" v-model="payload" spellcheck="false"></textarea>
      </div>

      <div class="acm-actions">
        <button class="acm-btn" @click="formatPayload">{{ t.sendFormat }}</button>
        <button class="acm-btn" @click="compactPayload">{{ t.sendCompact }}</button>
        <span class="acm-spacer"></span>
        <button class="acm-btn acm-btn-primary acm-send" :disabled="!canSend" @click="send">{{ t.sendDo }}</button>
      </div>

      <div v-if="msg" class="acm-msg-inline" :class="{ err: msgErr }">{{ msg }}</div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { sdk } from '../tss'
import { fmt, i18n } from '../i18n'
import TipBubble from './TipBubble.vue'

const t = i18n.value

const props = defineProps<{
  /** 实时捕获里见过的节点（cmd3/cmd4，供 datalist 提示） */
  nodeHints: string[]
}>()

// 常用示例：覆盖 GUI 业务 / 指定节点 / 系统总览 三类典型形态（body 均为 {CommandA, Data} 两层包裹）
const PRESETS = [
  {
    key: 'task-list',
    label: 'MainGui · GetTaskList',
    c1: 'MainGui', c2: 'GetTaskList', c3: '', c4: '',
    body: JSON.stringify({ CommandA: 'GetTaskList', Data: { Page: 1, PageSize: 10 } }, null, 2),
  },
  {
    key: 'overview',
    label: 'MainGui · overview',
    c1: 'MainGui', c2: 'overview', c3: '', c4: '',
    body: JSON.stringify({ CommandA: 'overview', Data: {} }, null, 2),
  },
  {
    key: 'scan-exec',
    label: 'MainGui · excCommand（三级指令 = scan / 节点 UUID，控制器代转）',
    c1: 'MainGui', c2: 'excCommand', c3: 'scan', c4: '',
    body: JSON.stringify({ CommandA: 'excCommand', Data: {} }, null, 2),
  },
] as const

/**
 * 发送来源（2026-09-28）：把「从哪一端发出」映射到控制器**真实可用**的寻址。
 *
 * 依据（改前逐条核对过）：
 *   - GUI 角色在 v2 传输层只被放行 `MainGui` 与 `ProcessedTraffic`
 *     （TestSecTcpSec/tcpsec/identity.go channelAllow）—— 原先下拉里的 `toScan`
 *     **控制器根本没有这个通道**，发出去会被传输层丢弃（Ctl.TcpSec-21）或落到 default 告警；
 *   - 跨端（控制器本地 / 扫描节点 / AiAgent）只能由控制器按三级指令转发：
 *     `dispatch/GuiRelay.go` 的 guiRelayCommands 白名单 + `matchTarget`
 *     （留空=只到控制器；scan/aiagent=该类全部节点；也可以填具体节点 UUID）。
 */
type SrcKey = 'gui' | 'ctl' | 'scan' | 'aiagent'
const SOURCE_PRESETS: Record<SrcKey, { c1: string; c3: string }> = {
  gui: { c1: 'MainGui', c3: '' },
  ctl: { c1: 'MainGui', c3: '' },
  scan: { c1: 'MainGui', c3: 'scan' },
  aiagent: { c1: 'MainGui', c3: 'aiagent' },
}
/** 与控制器 dispatch/GuiRelay.go 的 guiRelayCommands 保持一致（经控制器转发到节点的二级指令白名单） */
const RELAY_COMMANDS = new Set(['httpReplay', 'excCommand', 'modifyNode', 'forwardToGuiNode', 'ReRequest', 'GetHookPacketDetail'])

const source = ref<SrcKey>('gui')

const srcWarn = computed(() => {
  if (source.value !== 'scan' && source.value !== 'aiagent') return ''
  const c2v = c2.value.trim()
  if (!c2v || RELAY_COMMANDS.has(c2v)) return ''
  return fmt(t.srcToScanWarn, { c2: c2v })
})

const sourceNote = computed(() => {
  if (srcWarn.value) return srcWarn.value
  if (source.value === 'ctl') return t.sendSourceCtlNote
  if (source.value === 'gui') return ''
  return fmt(t.sendSourceNote, {
    c1: c1.value === 'custom' ? c1Custom.value.trim() : c1.value,
    c3: c3.value.trim() || '（留空 = 只发控制器）',
  })
})

/** 切换来源：填好一级/三级指令；跨端时若二级指令不在转发白名单，给出最常用的 excCommand */
function applySource(): void {
  const p = SOURCE_PRESETS[source.value]
  c1.value = p.c1
  c1Custom.value = ''
  c3.value = p.c3
  comboOpen.value = false
  const c2v = c2.value.trim()
  if ((source.value === 'scan' || source.value === 'aiagent') && !RELAY_COMMANDS.has(c2v)) {
    c2.value = 'excCommand'
    if (payload.value.trim() === '') {
      payload.value = JSON.stringify({ CommandA: 'excCommand', Data: {} }, null, 2)
    }
    if (presetKey.value) presetKey.value = ''
  }
}

const c1 = ref<string>('MainGui')
const c1Custom = ref('')
const c2 = ref('')
const c3 = ref('')
const c4 = ref('')
const payload = ref(JSON.stringify({ CommandA: 'GetTaskList', Data: {} }, null, 2))
const presetKey = ref('')
const msg = ref('')
const msgErr = ref(false)

const nodeHints = computed(() => props.nodeHints)

// ── 三级指令自绘下拉（2026-09-27）：按输入过滤已见过的节点/目标，mousedown.prevent 防失焦 ──
const comboOpen = ref(false)
const comboItems = computed<string[]>(() => {
  const q = c3.value.toLowerCase()
  const all = props.nodeHints
  const hit = q ? all.filter((n) => n.toLowerCase().includes(q)) : all
  return hit.slice(0, 50)
})
function pickCombo(n: string): void {
  c3.value = n
  comboOpen.value = false
}

const parsedPayload = computed<any>(() => {
  const text = payload.value.trim()
  if (!text) return undefined
  try { return JSON.parse(text) } catch { return undefined }
})
const jsonOk = computed(() => parsedPayload.value !== undefined)
const canSend = computed(() => {
  const c1v = c1.value === 'custom' ? c1Custom.value.trim() : c1.value
  return !!c1v && !!c2.value.trim() && jsonOk.value
})

function applyPreset(): void {
  const p = PRESETS.find((x) => x.key === presetKey.value)
  if (!p) return
  c1.value = p.c1
  c2.value = p.c2
  c3.value = p.c3
  c4.value = p.c4
  payload.value = p.body
  // 示例也会决定来源（三级指令 scan/aiagent ⇒ 从该类节点发出），否则表单会自相矛盾
  syncSourceFromFields()
}

/** 按当前三级指令反推来源（示例填充后调用；用户手改三级指令时也保持一致） */
function syncSourceFromFields(): void {
  const c3v = c3.value.trim().toLowerCase()
  if (c3v === 'scan') source.value = 'scan'
  else if (c3v === 'aiagent') source.value = 'aiagent'
  else if (!c3v) source.value = source.value === 'ctl' ? 'ctl' : 'gui'
}

function formatPayload(): void {
  if (parsedPayload.value === undefined) { showMsg(fmt(t.sendInvalidJson, { msg: 'JSON.parse' }), true); return }
  payload.value = JSON.stringify(parsedPayload.value, null, 2)
}

function compactPayload(): void {
  if (parsedPayload.value === undefined) { showMsg(fmt(t.sendInvalidJson, { msg: 'JSON.parse' }), true); return }
  payload.value = JSON.stringify(parsedPayload.value)
}

function showMsg(text: string, isErr = false): void {
  msg.value = text
  msgErr.value = isErr
  setTimeout(() => { msg.value = '' }, 6000)
}

const emit = defineEmits<{
  /** 发送成功（2026-09-27）：App 层登记待匹配参数并切到「GUI」页签，帧到达后表格内高亮。
   *  注意：**发出**的帧永远在本机链路（send），所以高亮页签始终是「GUI」；跨端时的回包
   *  才按来源落到对应页签（成功提示里会说明，见 sendOkRelay）。 */
  (e: 'sent', payload: { cmd1: string; cmd2: string; cmd3: string; cmd4: string; body: string }): void
}>()

async function send(): Promise<void> {
  const c1v = c1.value === 'custom' ? c1Custom.value.trim() : c1.value
  if (!c1v || !c2.value.trim() || !jsonOk.value) return
  try {
    await sdk().tcp.send(c1v, c2.value.trim(), c3.value.trim(), c4.value.trim(), payload.value)
    emit('sent', { cmd1: c1v, cmd2: c2.value.trim(), cmd3: c3.value.trim(), cmd4: c4.value.trim(), body: payload.value.trim() })
    const srcLabel = source.value === 'scan' ? t.srcScan : source.value === 'aiagent' ? t.srcAi : ''
    showMsg(srcLabel ? fmt(t.sendOkRelay, { src: srcLabel }) : t.sendOk)
  } catch (e: any) {
    showMsg(fmt(t.sendFailed, { msg: String(e?.message || e) }), true)
  }
}
</script>
