<!--
  /src/components/subcomponent/AiAgent/ExternalToolPanel.vue
  「外部工具调用」tab（2026-09-19 新增；位于「内置工具」右侧的独立 tab）

  外部工具 = 用户经 GUI 下发、由控制器签名验证通过后才可被 AI 调用的扩展技能。
  安全模型（面板上每个交互都围绕它）：
   1. 必须经 GUI 下发（DistributeAiExternalTool）→ 控制器解压落盘 + 自动签名 → 广播全部在线 AiAgent；
      只有带签名（sig.json）的工具才会被 AiAgent 加载。
   2. 用户私自拷进 externaltools 目录的工具没有签名 → AiAgent 不加载，但会上报清单，
      本面板据此列出"可能是恶意工具"。
   3. 自动签名必须由用户输入签名口令授权 —— 否则"自动签名"就成了把签名机制作废的静默后门。
   4. 控制器签名密钥对由完整性台账保护；被篡改时禁止签名，并在此给出处置步骤。

  样式与同级 tab（SkillLibTab / PromptGroupTab）保持一致：同一套 .ai-btn 按钮族、
  同一套输入框/列表/胶囊样式与配色（#4a80f0 主色 / #e2e8f0 描边 / #f8fafc 底）。
-->
<template>
  <div class="et-tab">
    <!-- ===== 工具栏（与 sk-toolbar 同款） ===== -->
    <div class="et-toolbar">
      <span class="et-title">{{ $t('AiAgent.ExtTool.Title') }}</span>
      <span class="et-count">{{ $t('AiAgent.ExtTool.Summary', { local: extLocal.length, agents: extOnlineAgents }) }}</span>
      <span class="et-grow"></span>
      <button class="ai-btn ai-btn-sm" @click="refresh">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>
        {{ $t('common.refresh') }}
      </button>
      <button class="ai-btn ai-btn-sm" @click="openPassDialog">
        {{ extSignPassSet ? $t('AiAgent.ExtTool.ChangeSignPass') : $t('AiAgent.ExtTool.SetSignPass') }}
      </button>
      <button class="ai-btn ai-btn-primary ai-btn-sm" @click="openDistDialog">
        {{ $t('AiAgent.ExtTool.Distribute') }}
      </button>
    </div>

    <!-- ===== 控制器签名密钥对完整性 =====
         密钥对是整套签名信任的根：被替换成攻击者的密钥后，所有"已签名"工具都可能是他签的，
         而界面看起来完全正常。故常驻展示指纹与状态，被篡改时给出可操作的处置步骤。 -->
    <div v-if="keyIntegrity" class="et-strip" :class="keyTampered ? 'et-strip-danger' : 'et-strip-ok'">
      <span class="et-strip-icon">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4"/></svg>
      </span>
      <span class="et-strip-title">{{ $t('AiAgent.ExtTool.KeyTitle') }}</span>
      <span class="et-badge" :class="keyBadgeClass">{{ keyBadgeText }}</span>
      <span class="et-chip">#{{ keyIntegrity.generation || 1 }}</span>
      <span class="et-muted">{{ $t('AiAgent.ExtTool.KeyFingerprint') }}: {{ keyIntegrity.pubShort || '-' }}</span>
      <span v-if="keyIntegrity.recordedAt" class="et-muted">{{ $t('AiAgent.ExtTool.KeyRecordedAt') }}: {{ keyIntegrity.recordedAt }}</span>
      <span class="et-grow"></span>
      <button class="ai-btn ai-btn-sm" @click="openResetKeyDialog">{{ $t('AiAgent.ExtTool.ResetKeypair') }}</button>
      <div v-if="keyTampered" class="et-strip-detail">
        <div class="et-strip-msg">{{ keyIntegrity.detail }}</div>
        <div class="et-strip-steps">{{ $t('AiAgent.ExtTool.KeyTamperedSteps', { dir: keyIntegrity.keyDir || '-' }) }}</div>
      </div>
    </div>

    <!-- ===== 未签名/验签失败告警 ===== -->
    <div v-if="unsignedRows.length || failedRows.length" class="et-strip et-strip-danger">
      <span class="et-strip-icon">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
      </span>
      <span class="et-strip-title">{{ $t('AiAgent.ExtTool.UnsignedWarn', { n: unsignedRows.length + failedRows.length }) }}</span>
      <span class="et-chip danger" v-for="row in unsignedRows.concat(failedRows)" :key="row.target + '/' + row.toolDir">
        {{ row.toolDir }} · {{ badgeText(row.signStatus || 'unsigned') }}
      </span>
      <span class="et-grow"></span>
      <button class="ai-btn ai-btn-primary ai-btn-sm" @click="openSignDialog">{{ $t('AiAgent.ExtTool.AuthorizeSign') }}</button>
      <div class="et-strip-detail">
        <div class="et-strip-msg">{{ $t('AiAgent.ExtTool.UnsignedWarnHint') }}</div>
      </div>
    </div>

    <!-- ===== 工具清单 ===== -->
    <div class="et-body">
      <div class="et-section">
        <span>{{ $t('AiAgent.ExtTool.LocalSection') }}</span>
        <span class="et-muted">{{ extRootDir || '-' }}</span>
      </div>
      <div v-for="item in extLocal" :key="item.toolDir" class="et-card">
        <div class="et-card-head">
          <span class="et-name">{{ item.name || item.toolDir }}</span>
          <span class="et-badge" :class="badgeClass(item.signStatus)">{{ badgeText(item.signStatus) }}</span>
          <span class="et-chip">{{ item.runtime || 'exec' }}</span>
          <span class="et-badge" :class="permClass(item.perm)">P{{ item.perm }} {{ permText(item.perm) }}</span>
          <span class="et-grow"></span>
          <button class="ai-btn ai-btn-sm ai-btn-danger" @click="deleteTool(item.toolDir)">{{ $t('common.delete') }}</button>
        </div>
        <div class="et-desc">{{ item.description || '-' }}</div>
        <div v-if="item.usage" class="et-usage">{{ item.usage }}</div>
        <div class="et-meta">
          <span>{{ $t('AiAgent.ExtTool.Entry') }}: <code>{{ item.entry || '-' }}</code></span>
          <span>{{ $t('AiAgent.ExtTool.FileCount') }}: {{ item.fileCount }}</span>
          <span>{{ $t('AiAgent.ExtTool.Size') }}: {{ fmtSize(item.sizeBytes) }}</span>
          <span v-if="item.version">{{ $t('AiAgent.ExtTool.Version') }}: {{ item.version }}</span>
          <span v-if="item.packageHash">{{ $t('AiAgent.ExtTool.PackageHash') }}: <code>{{ shortHash(item.packageHash) }}</code></span>
          <span v-if="item.signNote">{{ $t('AiAgent.ExtTool.SignNote') }}: {{ item.signNote }}</span>
        </div>
        <div v-if="item.error" class="et-error">{{ item.error }}</div>
      </div>
      <div v-if="!extLocal.length" class="et-empty">{{ $t('AiAgent.ExtTool.EmptyLocal') }}</div>

      <div class="et-section">
        <span>{{ $t('AiAgent.ExtTool.AgentSection') }}</span>
        <span class="et-muted">{{ $t('AiAgent.ExtTool.OnlineAgents', { n: extOnlineAgents }) }}</span>
      </div>
      <div v-for="inv in extAgents" :key="inv.NodeUUID" class="et-agent">
        <div class="et-card-head">
          <span class="et-name">{{ nodeName(inv.NodeUUID) }}</span>
          <span class="et-muted">{{ inv.NodeUUID }}</span>
          <span class="et-badge" :class="inv.KeyPub ? 'ok' : 'unknown'">
            {{ inv.KeyPub ? $t('AiAgent.ExtTool.KeySynced') : $t('AiAgent.ExtTool.KeyMissing') }}
          </span>
        </div>
        <div v-if="!inv.Tools || !inv.Tools.length" class="et-empty">{{ $t('AiAgent.ExtTool.EmptyAgent') }}</div>
        <div v-for="t in inv.Tools" :key="t.toolDir" class="et-card">
          <div class="et-card-head">
            <span class="et-name">{{ t.name || t.toolDir }}</span>
            <span class="et-badge" :class="badgeClass(t.signStatus)">{{ badgeText(t.signStatus) }}</span>
            <span class="et-chip">{{ t.runtime || 'exec' }}</span>
            <span class="et-grow"></span>
            <button class="ai-btn ai-btn-sm ai-btn-danger" @click="deleteTool(t.toolDir, false)">{{ $t('common.delete') }}</button>
          </div>
          <div class="et-desc">{{ t.description || '-' }}</div>
          <div class="et-meta">
            <span>{{ $t('AiAgent.ExtTool.Entry') }}: <code>{{ t.entry || '-' }}</code></span>
            <span>{{ $t('AiAgent.ExtTool.FileCount') }}: {{ t.fileCount }}</span>
          </div>
          <div v-if="t.error" class="et-error">{{ t.error }}</div>
        </div>
      </div>
      <div v-if="!extAgents.length" class="et-empty">{{ $t('AiAgent.ExtTool.EmptyAgents') }}</div>
    </div>

    <!-- ===== 下发外部工具弹窗 ===== -->
    <div v-if="distDialog.visible" class="et-mask" @click.self="distDialog.visible = false">
      <div class="et-dialog">
        <div class="et-dialog-title">{{ $t('AiAgent.ExtTool.DistributeTitle') }}</div>
        <div class="et-form">
          <div class="et-field">
            <label>{{ $t('AiAgent.ExtTool.FieldName') }} <em>*</em></label>
            <input v-model="distDialog.name" maxlength="64" :placeholder="$t('AiAgent.ExtTool.PhName')">
            <div class="et-hint">{{ $t('AiAgent.ExtTool.PhNameHint') }}</div>
          </div>
          <div class="et-field">
            <label>{{ $t('AiAgent.ExtTool.FieldDescription') }} <em>*</em></label>
            <textarea v-model="distDialog.description" rows="2" :placeholder="$t('AiAgent.ExtTool.PhDescription')"></textarea>
          </div>
          <div class="et-field">
            <label>{{ $t('AiAgent.ExtTool.FieldUsage') }}</label>
            <textarea v-model="distDialog.usage" rows="4" :placeholder="$t('AiAgent.ExtTool.PhUsage')"></textarea>
          </div>
          <div class="et-row">
            <div class="et-field">
              <label>{{ $t('AiAgent.ExtTool.FieldRuntime') }}</label>
              <select v-model="distDialog.runtime">
                <option value="exec">{{ $t('AiAgent.ExtTool.RuntimeExec') }}</option>
                <option value="wasm">{{ $t('AiAgent.ExtTool.RuntimeWasm') }}</option>
              </select>
            </div>
            <div class="et-field">
              <label>{{ $t('AiAgent.ExtTool.FieldPerm') }}</label>
              <select v-model.number="distDialog.perm">
                <option :value="0">P0 {{ permText(0) }}</option>
                <option :value="1">P1 {{ permText(1) }}</option>
                <option :value="2">P2 {{ permText(2) }}</option>
              </select>
            </div>
            <div class="et-field">
              <label>{{ $t('AiAgent.ExtTool.FieldTimeout') }}</label>
              <input v-model.number="distDialog.timeoutSec" type="number" min="5" max="600">
            </div>
          </div>
          <div class="et-row">
            <div class="et-field">
              <label>{{ $t('AiAgent.ExtTool.FieldEntry') }}</label>
              <input v-model="distDialog.entry" :placeholder="$t('AiAgent.ExtTool.PhEntry')">
            </div>
            <div class="et-field">
              <label>{{ $t('AiAgent.ExtTool.FieldVersion') }}</label>
              <input v-model="distDialog.version" maxlength="32" placeholder="1.0.0">
            </div>
            <div class="et-field">
              <label>{{ $t('AiAgent.ExtTool.FieldAuthor') }}</label>
              <input v-model="distDialog.author" maxlength="64">
            </div>
          </div>
          <div class="et-field">
            <label>{{ $t('AiAgent.ExtTool.FieldPackage') }} <em>*</em></label>
            <input ref="pkgInput" type="file" accept=".zip" style="display:none" @change="onPkgSelected">
            <div class="et-pkg-row">
              <button class="ai-btn ai-btn-sm" @click="pkgInput?.click()">{{ $t('AiAgent.ExtTool.PickZip') }}</button>
              <span v-if="distDialog.fileName" class="et-muted">
                {{ distDialog.fileName }} ({{ fmtSize(distDialog.fileSize) }})
              </span>
              <span v-else class="et-hint">{{ $t('AiAgent.ExtTool.PickZipHint') }}</span>
            </div>
          </div>
          <label class="et-check">
            <input v-model="distDialog.overwrite" type="checkbox">
            {{ $t('AiAgent.ExtTool.Overwrite') }}
          </label>
        </div>
        <div class="et-tip">{{ $t('AiAgent.ExtTool.DistributeTip') }}</div>
        <div class="et-actions">
          <button class="ai-btn" @click="distDialog.visible = false">{{ $t('common.cancel') }}</button>
          <button class="ai-btn ai-btn-primary" :disabled="distDialog.busy" @click="confirmDistribute">
            {{ distDialog.busy ? $t('AiAgent.ExtTool.Uploading') : $t('AiAgent.ExtTool.Distribute') }}
          </button>
        </div>
      </div>
    </div>

    <!-- ===== 授权自动签名弹窗（必须输入签名口令） ===== -->
    <div v-if="signDialog.visible" class="et-mask" @click.self="signDialog.visible = false">
      <div class="et-dialog">
        <div class="et-dialog-title">{{ $t('AiAgent.ExtTool.AuthorizeSignTitle') }}</div>
        <div class="et-warn">{{ $t('AiAgent.ExtTool.AuthorizeSignWarn') }}</div>
        <div class="et-pick-list">
          <label v-for="row in signDialog.rows" :key="row.target + '/' + row.toolDir" class="et-check">
            <input v-model="row.checked" type="checkbox">
            <span class="et-name">{{ row.toolDir }}</span>
            <span class="et-badge" :class="badgeClass(row.signStatus)">{{ badgeText(row.signStatus) }}</span>
            <span class="et-muted">{{ row.targetName || row.target }}</span>
          </label>
        </div>
        <div class="et-field">
          <label>
            {{ signDialog.needSetPass ? $t('AiAgent.ExtTool.NewSignPass') : $t('AiAgent.ExtTool.SignPass') }}
            <em>*</em>
          </label>
          <input
            ref="passInput"
            v-model="signDialog.pass"
            type="password"
            autocomplete="new-password"
            :placeholder="signDialog.needSetPass ? $t('AiAgent.ExtTool.PhNewSignPass') : $t('AiAgent.ExtTool.PhSignPass')"
            @keyup.enter="confirmAuthorizeSign"
          >
          <div class="et-hint">{{ $t('AiAgent.ExtTool.SignPassHint') }}</div>
        </div>
        <div v-if="signDialog.needSetPass" class="et-field">
          <label>{{ $t('AiAgent.ExtTool.ConfirmSignPass') }} <em>*</em></label>
          <input v-model="signDialog.pass2" type="password" autocomplete="new-password">
        </div>
        <div class="et-actions">
          <button class="ai-btn" @click="signDialog.visible = false">{{ $t('common.cancel') }}</button>
          <button class="ai-btn ai-btn-primary" :disabled="signDialog.busy" @click="confirmAuthorizeSign">
            {{ signDialog.busy ? $t('common.loadingDots') : $t('AiAgent.ExtTool.ConfirmSign') }}
          </button>
        </div>
      </div>
    </div>

    <!-- ===== 重新生成签名密钥对（口令闸门） ===== -->
    <div v-if="resetKeyDialog.visible" class="et-mask" @click.self="resetKeyDialog.visible = false">
      <div class="et-dialog et-dialog-sm">
        <div class="et-dialog-title">{{ $t('AiAgent.ExtTool.ResetKeypairTitle') }}</div>
        <div class="et-warn">{{ $t('AiAgent.ExtTool.ResetKeypairWarn') }}</div>
        <div class="et-field">
          <label>
            {{ resetKeyDialog.needSetPass ? $t('AiAgent.ExtTool.NewSignPass') : $t('AiAgent.ExtTool.SignPass') }}
            <em>*</em>
          </label>
          <input
            ref="resetPassInput"
            v-model="resetKeyDialog.pass"
            type="password"
            autocomplete="new-password"
            :placeholder="resetKeyDialog.needSetPass ? $t('AiAgent.ExtTool.PhNewSignPass') : $t('AiAgent.ExtTool.PhSignPass')"
            @keyup.enter="confirmResetKeypair"
          >
        </div>
        <div v-if="resetKeyDialog.needSetPass" class="et-field">
          <label>{{ $t('AiAgent.ExtTool.ConfirmSignPass') }} <em>*</em></label>
          <input v-model="resetKeyDialog.pass2" type="password" autocomplete="new-password">
        </div>
        <div class="et-hint">{{ $t('AiAgent.ExtTool.ResetKeypairHint') }}</div>
        <div class="et-actions">
          <button class="ai-btn" @click="resetKeyDialog.visible = false">{{ $t('common.cancel') }}</button>
          <button class="ai-btn ai-btn-primary" :disabled="resetKeyDialog.busy" @click="confirmResetKeypair">
            {{ resetKeyDialog.busy ? $t('common.loadingDots') : $t('AiAgent.ExtTool.ResetKeypairConfirm') }}
          </button>
        </div>
      </div>
    </div>

    <!-- ===== 设置/修改签名口令弹窗 ===== -->
    <div v-if="passDialog.visible" class="et-mask" @click.self="passDialog.visible = false">
      <div class="et-dialog et-dialog-sm">
        <div class="et-dialog-title">{{ extSignPassSet ? $t('AiAgent.ExtTool.ChangeSignPass') : $t('AiAgent.ExtTool.SetSignPass') }}</div>
        <div v-if="extSignPassSet" class="et-field">
          <label>{{ $t('AiAgent.ExtTool.OldSignPass') }}</label>
          <input v-model="passDialog.oldPass" type="password" autocomplete="current-password">
        </div>
        <div class="et-field">
          <label>{{ $t('AiAgent.ExtTool.NewSignPass') }}</label>
          <input v-model="passDialog.newPass" type="password" autocomplete="new-password">
        </div>
        <div class="et-field">
          <label>{{ $t('AiAgent.ExtTool.ConfirmSignPass') }}</label>
          <input v-model="passDialog.newPass2" type="password" autocomplete="new-password">
        </div>
        <div class="et-hint">{{ $t('AiAgent.ExtTool.SignPassHint') }}</div>
        <div class="et-actions">
          <button class="ai-btn" @click="passDialog.visible = false">{{ $t('common.cancel') }}</button>
          <button class="ai-btn ai-btn-primary" :disabled="passDialog.busy" @click="confirmSetPass">{{ $t('common.ok') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
/**
 * ExternalToolPanel.vue —— AI 渗透代理「外部工具调用」tab（2026-09-19 新增）
 *
 * 位置：「内置工具」tab 右侧的独立 tab（用户要求：外部工具单独放一个 tab）。
 *
 * 外部工具的安全模型（面板上每个交互都围绕它）：
 *  1. 用户必须通过 GUI 下发（DistributeAiExternalTool）→ 控制器解压落盘 + 自动签名
 *     → 广播给**所有在线 AiAgent**；只有带签名（sig.json）的工具才会被 AiAgent 加载。
 *  2. 用户私自拷贝进 externaltools 目录的工具没有签名 → AiAgent 不加载，但会上报清单，
 *     本面板据此列出"可能是恶意工具"。
 *  3. 自动签名必须由用户**输入签名口令**授权（AutoSignAiExternalTool）——
 *     否则"自动签名"就成了把签名机制作废的静默后门。
 *  4. 控制器签名密钥对由完整性台账保护（篡改留痕 + 禁止签名）；被篡改时此处给出处置步骤。
 *
 * 分工：面板只负责展示与发起指令，全部校验/签名在控制器侧完成。
 */
import { ref, computed, onMounted, onUnmounted, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import tcpBus from '@/components/js/utils/tcpBus'
import { unwrapAiPayload, cacheExtToolData, getCachedExtToolData } from './aiConfigBus'
import { $alert } from '@/components/js/utils/alert'

const { t } = useI18n()

interface ExtLocalItem {
  toolDir: string; name: string; description: string; usage?: string; entry: string; runtime: string
  version?: string; author?: string; perm: number; timeoutSec: number; packageHash: string
  fileCount: number; signStatus: string; signSource?: string; signTime?: string; signNote?: string
  sizeBytes: number; hasManifest: boolean; error?: string
}
interface ExtAgentItem {
  toolDir: string; name: string; description: string; usage?: string; entry: string; runtime: string
  version?: string; perm: number; timeoutSec: number; packageHash: string; fileCount: number
  signStatus: string; signSource?: string; signNote?: string; error?: string
}
interface ExtAgentInv { NodeUUID: string; KeyPub: string; RootDir: string; Tools: ExtAgentItem[] }
interface ExtUnsignedRow {
  target: string; targetName: string; toolDir: string; name: string
  signStatus?: string; fileCount?: number; error?: string
}

const props = defineProps<{ agentNames?: Record<string, string> }>()

const extLocal = ref<ExtLocalItem[]>([])
const extAgents = ref<ExtAgentInv[]>([])
const extUnsigned = ref<ExtUnsignedRow[]>([])
const extFailed = ref<ExtUnsignedRow[]>([])
const extSignPassSet = ref(false)
const extRootDir = ref('')
const extOnlineAgents = ref(0)

// 控制器签名密钥对完整性：status=ok/tampered/missing/error/no_record
const keyIntegrity = ref<any>(null)
const keyTampered = computed<boolean>(() => {
  const s = String(keyIntegrity.value?.status || '')
  return s === 'tampered' || s === 'error'
})
const keyBadgeClass = computed<string>(() => {
  const s = String(keyIntegrity.value?.status || '')
  if (s === 'ok') return 'ok'
  if (s === 'tampered' || s === 'error') return 'bad'
  return 'unknown'
})
const keyBadgeText = computed<string>(() => {
  switch (String(keyIntegrity.value?.status || '')) {
    case 'ok': return t('AiAgent.ExtTool.KeyStatusOk')
    case 'tampered': return t('AiAgent.ExtTool.KeyStatusTampered')
    case 'missing': return t('AiAgent.ExtTool.KeyStatusRegenerated')
    case 'error': return t('AiAgent.ExtTool.KeyStatusError')
    default: return t('AiAgent.ExtTool.KeyStatusUnknown')
  }
})

// 未签名与验签失败分开统计：前者是"私自拷贝进来还没签名"，后者是"签名过但被改过"，
// 两者处置都是"授权签名/重新下发"，但后者更可疑。
const unsignedRows = computed<ExtUnsignedRow[]>(() => extUnsigned.value)
const failedRows = computed<ExtUnsignedRow[]>(() => extFailed.value)

const nodeName = (uuid: string): string => props.agentNames?.[uuid] || uuid

const permText = (p: number): string => (p === 0 ? t('AiAgent.Sandbox.Full') : p === 1 ? t('AiAgent.Sandbox.HighRiskWarn') : t('AiAgent.Sandbox.ConfirmAll'))
const permClass = (p: number): string => (p === 0 ? 'safe' : p === 1 ? 'warn' : 'confirm')
const badgeClass = (s: string): string => (s === 'verified' ? 'ok' : s === 'verify_failed' ? 'bad' : 'unknown')
const badgeText = (s: string): string => (s === 'verified' ? t('AiAgent.ExtTool.BadgeVerified') : s === 'verify_failed' ? t('AiAgent.ExtTool.BadgeFailed') : t('AiAgent.ExtTool.BadgeUnsigned'))
const shortHash = (h: string): string => (h && h.length > 16 ? h.slice(0, 16) + '…' : h || '-')
const fmtSize = (n: number): string => {
  const v = Number(n) || 0
  if (v < 1024) return v + ' B'
  if (v < 1024 * 1024) return (v / 1024).toFixed(1) + ' KB'
  return (v / 1024 / 1024).toFixed(2) + ' MB'
}

// ===== 数据加载 =====
const refresh = (): void => {
  window.api?.TcpSend('MainGui', 'GetAiExternalToolList', '', '',
    JSON.stringify({ CommandA: 'GetAiExternalToolList', Data: {} }))?.catch(() => {})
}

const applyExtToolData = (d: any): void => {
  if (!d) return
  extLocal.value = (d.local || []) as ExtLocalItem[]
  extAgents.value = (d.agents || []) as ExtAgentInv[]
  extUnsigned.value = (d.unsigned || []) as ExtUnsignedRow[]
  extFailed.value = (d.verifyFailed || []) as ExtUnsignedRow[]
  extSignPassSet.value = !!d.signPassSet
  extRootDir.value = String(d.rootDir || '')
  extOnlineAgents.value = Number(d.onlineAgents || 0)
  if (d.keyIntegrity) keyIntegrity.value = d.keyIntegrity
}

const handleExtListResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'GetAiExternalToolListResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d || d.success === false) return
  applyExtToolData(d)
  cacheExtToolData(d)
}

// 节点上报"发现未签名工具"的实时提示：不必等用户点刷新
const handleUnsignedNotice = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'AiExternalToolUnsignedNotice' || !data) return
  refresh()
}

const handleInstallAck = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'AiExternalToolInstallAck' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  if (d.Success) refresh()
}

const handleDistResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'DistributeAiExternalToolResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  distDialog.value.busy = false
  if (d.success) {
    distDialog.value.visible = false
    $alert.success(t('AiAgent.ExtTool.Distribute'), String(d.message || ''))
    refresh()
  } else {
    $alert.error(t('AiAgent.ExtTool.Distribute'), String(d.error || ''))
  }
}

const handleAutoSignResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'AutoSignAiExternalToolResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  signDialog.value.busy = false
  // 无论成败都清空口令：口令只在这一次请求里用，不回显、不留在内存
  signDialog.value.pass = ''
  signDialog.value.pass2 = ''
  if (d.success) {
    signDialog.value.visible = false
    extSignPassSet.value = true
    $alert.success(t('AiAgent.ExtTool.AuthorizeSignTitle'), String(d.message || ''))
    refresh()
  } else {
    $alert.error(t('AiAgent.ExtTool.AuthorizeSignTitle'), String(d.error || ''))
  }
}

const handleSetPassResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'SetExtToolSignPassResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  passDialog.value.busy = false
  passDialog.value.oldPass = ''
  passDialog.value.newPass = ''
  passDialog.value.newPass2 = ''
  if (d.success) {
    passDialog.value.visible = false
    extSignPassSet.value = true
    $alert.success(t('AiAgent.ExtTool.SignPass'), String(d.message || ''))
  } else {
    $alert.error(t('AiAgent.ExtTool.SignPass'), String(d.error || ''))
  }
}

const handleDeleteResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'DeleteAiExternalToolResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  if (d.success) {
    $alert.success(t('common.delete'), String(d.message || ''))
    refresh()
  } else {
    $alert.error(t('common.delete'), String(d.error || ''))
  }
}

const handleResetKeyResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'ResetWasmKeypairResult' || !data) return
  const d = unwrapAiPayload(data)
  if (!d) return
  resetKeyDialog.value.busy = false
  // 口令只在这一次请求里用：无论成败都立刻清空，不留在内存/不回显
  resetKeyDialog.value.pass = ''
  resetKeyDialog.value.pass2 = ''
  if (d.success) {
    resetKeyDialog.value.visible = false
    if (d.keyIntegrity) keyIntegrity.value = d.keyIntegrity
    extSignPassSet.value = true
    $alert.success(t('AiAgent.ExtTool.ResetKeypairTitle'), String(d.message || ''))
    refresh()
  } else {
    $alert.error(t('AiAgent.ExtTool.ResetKeypairTitle'), String(d.error || ''))
  }
}

// ===== 下发弹窗 =====
const pkgInput = ref<HTMLInputElement | null>(null)
const distDialog = ref({
  visible: false, busy: false,
  name: '', description: '', usage: '', entry: '', runtime: 'exec',
  perm: 2, timeoutSec: 60, version: '', author: '',
  packageBase64: '', fileName: '', fileSize: 0, isZip: true, overwrite: false
})

const openDistDialog = (): void => {
  distDialog.value = {
    visible: true, busy: false,
    name: '', description: '', usage: '', entry: '', runtime: 'exec',
    // 默认 P2「完全用户确认」：外部工具是用户自带代码，默认最保守，由用户显式放宽
    perm: 2, timeoutSec: 60, version: '', author: '',
    packageBase64: '', fileName: '', fileSize: 0, isZip: true, overwrite: false
  }
}

const readFileAsBase64 = (file: File): Promise<string> =>
  new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const result = reader.result as string
      const idx = result.indexOf(';base64,')
      resolve(idx > 0 ? result.slice(idx + 8) : result)
    }
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })

const MAX_PKG_BYTES = 64 * 1024 * 1024

const onPkgSelected = async (e: Event): Promise<void> => {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = '' // 允许重复选择同一个文件
  if (!file) return
  if (!file.name.toLowerCase().endsWith('.zip')) {
    $alert.error(t('AiAgent.ExtTool.FieldPackage'), t('AiAgent.ExtTool.OnlyZip'))
    return
  }
  if (file.size > MAX_PKG_BYTES) {
    $alert.error(t('AiAgent.ExtTool.FieldPackage'), t('AiAgent.ExtTool.PackageTooBig'))
    return
  }
  try {
    distDialog.value.packageBase64 = await readFileAsBase64(file)
    distDialog.value.fileName = file.name
    distDialog.value.fileSize = file.size
    // 工具名留空时用 zip 文件名兜底（去掉扩展名、非法字符换下划线）
    if (!distDialog.value.name) {
      distDialog.value.name = file.name.replace(/\.zip$/i, '').replace(/[^a-zA-Z0-9_]/g, '_').toLowerCase()
    }
  } catch (err) {
    console.error('读取工具包失败', err)
    $alert.error(t('AiAgent.ExtTool.FieldPackage'), t('AiAgent.ExtTool.ReadFileFailed'))
  }
}

const NAME_RE = /^[a-z][a-z0-9_]{2,63}$/

const confirmDistribute = (): void => {
  const d = distDialog.value
  if (!NAME_RE.test(d.name)) {
    $alert.error(t('AiAgent.ExtTool.DistributeTitle'), t('AiAgent.ExtTool.NameInvalid'))
    return
  }
  if (!d.description.trim()) {
    $alert.error(t('AiAgent.ExtTool.DistributeTitle'), t('AiAgent.ExtTool.DescriptionRequired'))
    return
  }
  if (!d.packageBase64) {
    $alert.error(t('AiAgent.ExtTool.DistributeTitle'), t('AiAgent.ExtTool.PackageRequired'))
    return
  }
  d.busy = true
  window.api?.TcpSend('MainGui', 'DistributeAiExternalTool', '', '',
    JSON.stringify({
      CommandA: 'DistributeAiExternalTool',
      Data: {
        name: d.name, description: d.description, usage: d.usage, entry: d.entry,
        runtime: d.runtime, perm: d.perm, timeoutSec: d.timeoutSec,
        version: d.version, author: d.author,
        packageBase64: d.packageBase64, isZip: true, fileName: d.fileName,
        overwrite: d.overwrite, signNote: ''
      }
    }))?.catch(() => { d.busy = false })
}

// ===== 授权自动签名弹窗 =====
const passInput = ref<HTMLInputElement | null>(null)
const signDialog = ref<{
  visible: boolean; busy: boolean; needSetPass: boolean
  pass: string; pass2: string
  rows: Array<ExtUnsignedRow & { checked: boolean }>
}>({ visible: false, busy: false, needSetPass: false, pass: '', pass2: '', rows: [] })

const openSignDialog = (): void => {
  const rows = unsignedRows.value.concat(failedRows.value).map(r => ({ ...r, checked: true }))
  if (!rows.length) {
    $alert.info(t('AiAgent.ExtTool.AuthorizeSignTitle'), t('AiAgent.ExtTool.NoUnsigned'))
    return
  }
  signDialog.value = {
    visible: true, busy: false,
    // 口令尚未设置 → 本次同时完成"设置口令 + 授权签名"（两步合一，避免用户来回切弹窗）
    needSetPass: !extSignPassSet.value,
    pass: '', pass2: '', rows
  }
  nextTick(() => passInput.value?.focus())
}

const confirmAuthorizeSign = (): void => {
  const d = signDialog.value
  const chosen = d.rows.filter(r => r.checked)
  if (!chosen.length) {
    $alert.error(t('AiAgent.ExtTool.AuthorizeSignTitle'), t('AiAgent.ExtTool.NoSelection'))
    return
  }
  if (!d.pass) {
    $alert.error(t('AiAgent.ExtTool.AuthorizeSignTitle'), t('AiAgent.ExtTool.SignPassRequired'))
    return
  }
  if (d.needSetPass && d.pass.length < 6) {
    $alert.error(t('AiAgent.ExtTool.AuthorizeSignTitle'), t('AiAgent.ExtTool.SignPassTooShort'))
    return
  }
  if (d.needSetPass && d.pass !== d.pass2) {
    $alert.error(t('AiAgent.ExtTool.AuthorizeSignTitle'), t('AiAgent.ExtTool.SignPassMismatch'))
    return
  }
  const toolDirs: string[] = []
  const agentTools: Array<{ nodeUUID: string; toolDir: string }> = []
  for (const r of chosen) {
    if (r.target === 'controller') toolDirs.push(r.toolDir)
    else agentTools.push({ nodeUUID: r.target, toolDir: r.toolDir })
  }
  d.busy = true
  window.api?.TcpSend('MainGui', 'AutoSignAiExternalTool', '', '',
    JSON.stringify({
      CommandA: 'AutoSignAiExternalTool',
      Data: { pass: d.pass, setPass: d.needSetPass, toolDirs, agentTools, signNote: '' }
    }))?.catch(() => { d.busy = false })
}

// ===== 重新生成签名密钥对（口令闸门） =====
const resetPassInput = ref<HTMLInputElement | null>(null)
const resetKeyDialog = ref({ visible: false, busy: false, needSetPass: false, pass: '', pass2: '' })

const openResetKeyDialog = (): void => {
  resetKeyDialog.value = { visible: true, busy: false, needSetPass: !extSignPassSet.value, pass: '', pass2: '' }
  nextTick(() => resetPassInput.value?.focus())
}

const confirmResetKeypair = (): void => {
  const d = resetKeyDialog.value
  if (!d.pass) {
    $alert.error(t('AiAgent.ExtTool.ResetKeypairTitle'), t('AiAgent.ExtTool.SignPassRequired'))
    return
  }
  if (d.needSetPass && d.pass.length < 6) {
    $alert.error(t('AiAgent.ExtTool.ResetKeypairTitle'), t('AiAgent.ExtTool.SignPassTooShort'))
    return
  }
  if (d.needSetPass && d.pass !== d.pass2) {
    $alert.error(t('AiAgent.ExtTool.ResetKeypairTitle'), t('AiAgent.ExtTool.SignPassMismatch'))
    return
  }
  d.busy = true
  window.api?.TcpSend('MainGui', 'ResetWasmKeypair', '', '',
    JSON.stringify({
      CommandA: 'ResetWasmKeypair',
      Data: { pass: d.pass, setPass: d.needSetPass, reason: keyTampered.value ? 'tamper_recovery' : 'reset_by_user' }
    }))?.catch(() => { d.busy = false })
}

// ===== 设置/修改签名口令弹窗 =====
const passDialog = ref({ visible: false, busy: false, oldPass: '', newPass: '', newPass2: '' })

const openPassDialog = (): void => {
  passDialog.value = { visible: true, busy: false, oldPass: '', newPass: '', newPass2: '' }
}

const confirmSetPass = (): void => {
  const d = passDialog.value
  if (d.newPass.length < 6) {
    $alert.error(t('AiAgent.ExtTool.SignPass'), t('AiAgent.ExtTool.SignPassTooShort'))
    return
  }
  if (d.newPass !== d.newPass2) {
    $alert.error(t('AiAgent.ExtTool.SignPass'), t('AiAgent.ExtTool.SignPassMismatch'))
    return
  }
  d.busy = true
  window.api?.TcpSend('MainGui', 'SetExtToolSignPass', '', '',
    JSON.stringify({ CommandA: 'SetExtToolSignPass', Data: { oldPass: d.oldPass, newPass: d.newPass } }))
    .catch(() => { d.busy = false })
}

// ===== 删除 =====
// alsoAgents=true 同时通知所有在线 AiAgent 删除；false 只删控制器本地副本
const deleteTool = async (toolDir: string, alsoAgents = true): Promise<void> => {
  const ok = await $alert.confirm(
    t('AiAgent.ExtTool.DeleteTitle'),
    t('AiAgent.ExtTool.DeleteConfirm', { name: toolDir })
  )
  if (!ok) return
  window.api?.TcpSend('MainGui', 'DeleteAiExternalTool', '', '',
    JSON.stringify({ CommandA: 'DeleteAiExternalTool', Data: { toolDir, alsoAgents } }))?.catch(() => {})
}

// ===== 生命周期 =====
let unsubs: Array<() => void> = []
onMounted(() => {
  unsubs.push(tcpBus.on('GetAiExternalToolListResult', handleExtListResult, false))
  unsubs.push(tcpBus.on('DistributeAiExternalToolResult', handleDistResult, false))
  unsubs.push(tcpBus.on('AutoSignAiExternalToolResult', handleAutoSignResult, false))
  unsubs.push(tcpBus.on('SetExtToolSignPassResult', handleSetPassResult, false))
  unsubs.push(tcpBus.on('DeleteAiExternalToolResult', handleDeleteResult, false))
  unsubs.push(tcpBus.on('AiExternalToolInstallAck', handleInstallAck, false))
  unsubs.push(tcpBus.on('AiExternalToolUnsignedNotice', handleUnsignedNotice, false))
  unsubs.push(tcpBus.on('ResetWasmKeypairResult', handleResetKeyResult, false))
  // 先用缓存渲染，再拉一次最新（切 tab 回来时不闪空白）
  const cached = getCachedExtToolData()
  if (cached) applyExtToolData(cached)
  refresh()
})

onUnmounted(() => {
  unsubs.forEach(fn => fn())
  unsubs = []
})

defineExpose({ refresh, openSignDialog })
</script>

<style scoped>
/* ===== 容器与工具栏（对齐 SkillLibTab / PromptGroupTab 的同名结构） ===== */
.et-tab { display: flex; flex-direction: column; height: 100%; overflow: hidden; background: #fff; }
.et-toolbar {
  display: flex; align-items: center; gap: 8px; padding: 8px 14px;
  border-bottom: 1px solid #e2e8f0; background: #f8fafc; flex-shrink: 0;
}
.et-title { font-size: 12px; font-weight: 600; color: #1e293b; }
.et-count { font-size: 11px; color: #64748b; }
.et-grow { flex: 1; }
.et-muted { font-size: 11px; color: #64748b; word-break: break-all; }
.et-hint { font-size: 11px; color: #94a3b8; line-height: 1.5; }

/* ===== 常驻提示条（密钥完整性 / 未签名告警） ===== */
.et-strip {
  display: flex; align-items: center; gap: 8px; flex-wrap: wrap;
  padding: 7px 14px; border-bottom: 1px solid #e2e8f0; flex-shrink: 0;
}
.et-strip-ok { background: #f8fafc; }
.et-strip-danger { background: #fef2f2; border-bottom-color: #fecaca; }
.et-strip-icon { display: inline-flex; color: #64748b; flex-shrink: 0; }
.et-strip-danger .et-strip-icon { color: #dc2626; }
.et-strip-title { font-size: 12px; font-weight: 600; color: #1e293b; }
.et-strip-danger .et-strip-title { color: #b91c1c; }
.et-strip-detail { flex-basis: 100%; display: flex; flex-direction: column; gap: 4px; }
.et-strip-msg { font-size: 11px; color: #475569; line-height: 1.6; }
.et-strip-danger .et-strip-msg { color: #b91c1c; }
.et-strip-steps {
  font-size: 11px; color: #7f1d1d; line-height: 1.7; background: #fff;
  border: 1px solid #fecaca; border-radius: 3px; padding: 6px 8px; word-break: break-all;
}

/* ===== 徽章与胶囊（对齐 sk-item-badge / sk-tool-chip） ===== */
.et-badge { font-size: 10px; padding: 1px 6px; border-radius: 8px; flex-shrink: 0; white-space: nowrap; }
.et-badge.ok { background: #dcfce7; color: #15803d; }
.et-badge.bad { background: #fee2e2; color: #b91c1c; }
.et-badge.unknown { background: #fef3c7; color: #b45309; }
.et-badge.safe { background: #dcfce7; color: #15803d; }
.et-badge.warn { background: #ffedd5; color: #ea580c; }
.et-badge.confirm { background: #fee2e2; color: #b91c1c; }
.et-chip {
  font-size: 10px; padding: 1px 6px; border-radius: 3px; background: #e0e7ff; color: #3730a3;
  font-family: ui-monospace, 'JetBrains Mono', monospace; flex-shrink: 0;
}
.et-chip.danger { background: #fff; border: 1px solid #fecaca; color: #7f1d1d; }

/* ===== 清单 ===== */
.et-body { flex: 1; overflow-y: auto; padding: 10px 14px 16px; min-height: 0; }
.et-body::-webkit-scrollbar { width: 5px; }
.et-body::-webkit-scrollbar-track { background: #f1f5f9; }
.et-body::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 4px; }
.et-body::-webkit-scrollbar-thumb:hover { background: #94a3b8; }
.et-section {
  display: flex; align-items: baseline; gap: 8px; margin: 10px 0 8px;
  font-size: 12px; font-weight: 600; color: #1e293b;
  border-bottom: 1px solid #e2e8f0; padding-bottom: 6px;
}
.et-section:first-child { margin-top: 0; }
.et-card {
  background: #fff; border: 1px solid #e2e8f0; border-radius: 4px;
  padding: 9px 12px; margin-bottom: 8px; font-size: 12px;
}
.et-card:hover { border-color: #4a80f0; }
.et-card-head { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.et-name {
  font-size: 12px; font-weight: 600; color: #1e293b; word-break: break-all;
  font-family: ui-monospace, 'JetBrains Mono', monospace;
}
.et-desc { font-size: 12px; color: #475569; line-height: 1.6; margin-top: 4px; }
.et-usage {
  font-size: 11px; color: #64748b; line-height: 1.6; margin-top: 4px; white-space: pre-wrap;
  background: #f8fafc; border: 1px solid #f1f5f9; border-radius: 3px; padding: 6px 8px;
  max-height: 120px; overflow-y: auto;
}
.et-meta { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 5px; font-size: 11px; color: #64748b; }
.et-meta code { font-family: ui-monospace, 'JetBrains Mono', monospace; color: #475569; }
.et-error { margin-top: 5px; font-size: 11px; color: #b91c1c; line-height: 1.5; }
.et-agent { border-bottom: 1px dashed #e2e8f0; padding-bottom: 6px; margin-bottom: 8px; }
.et-agent:last-child { border-bottom: none; }
.et-empty { padding: 24px 20px; text-align: center; color: #64748b; font-size: 12px; }

/* ===== 弹窗 ===== */
.et-mask {
  position: fixed; inset: 0; z-index: 10001; background: rgba(15, 23, 42, .35);
  display: flex; align-items: center; justify-content: center;
}
.et-dialog {
  width: 620px; max-width: 94vw; max-height: 88vh; overflow-y: auto;
  background: #fff; border-radius: 8px; padding: 16px 18px;
  box-shadow: 0 12px 32px rgba(15, 23, 42, .22);
}
.et-dialog-sm { width: 420px; }
.et-dialog-title { font-size: 13px; font-weight: 600; color: #1e293b; }
.et-form { display: flex; flex-direction: column; gap: 10px; margin-top: 12px; }
.et-row { display: flex; gap: 10px; }
.et-row > .et-field { flex: 1; min-width: 0; }
.et-field { display: flex; flex-direction: column; gap: 4px; margin-bottom: 8px; }
.et-field label { font-size: 12px; color: #64748b; }
.et-field label em { color: #dc2626; font-style: normal; }
.et-field input, .et-field select, .et-field textarea {
  background: #f8fafc; color: #1e293b; border: 1px solid #e2e8f0;
  padding: 4px 8px; border-radius: 3px; font-size: 12px; font-family: inherit;
  width: 100%; box-sizing: border-box;
}
.et-field textarea { resize: vertical; }
.et-field input:focus, .et-field select:focus, .et-field textarea:focus {
  outline: 1px solid #4a80f0; border-color: #4a80f0;
}
.et-pkg-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.et-check { display: flex; align-items: center; gap: 6px; font-size: 12px; color: #1e293b; cursor: pointer; }
.et-pick-list {
  max-height: 180px; overflow-y: auto; margin: 10px 0;
  border: 1px solid #e2e8f0; border-radius: 4px; padding: 6px 8px;
  display: flex; flex-direction: column; gap: 6px;
}
.et-warn {
  margin-top: 10px; font-size: 12px; color: #b91c1c; line-height: 1.6;
  background: #fef2f2; border: 1px solid #fecaca; border-radius: 3px; padding: 7px 9px;
}
.et-tip {
  margin-top: 10px; font-size: 11px; color: #64748b; line-height: 1.6;
  background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 3px; padding: 7px 9px;
}
.et-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 14px; }

/* ===== 按钮（与 SkillLibTab / PromptGroupTab 完全一致的 .ai-btn 族） ===== */
.ai-btn {
  background: #e2e8f0; color: #1e293b; border: 1px solid #cbd5e1;
  padding: 5px 12px; border-radius: 4px; cursor: pointer; font-size: 12px;
  display: inline-flex; align-items: center; gap: 4px;
}
.ai-btn:hover { background: #cbd5e1; }
.ai-btn-primary { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.ai-btn-primary:hover { background: #3b6fd8; }
.ai-btn-primary:disabled { background: #94a3b8; border-color: #94a3b8; cursor: not-allowed; }
.ai-btn-sm { padding: 3px 8px; font-size: 11px; }
.ai-btn-danger { background: #fff; border-color: #fecaca; color: #b91c1c; }
.ai-btn-danger:hover { background: #fef2f2; }
</style>
