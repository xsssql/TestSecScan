<!-- src/components/UpdateCenter.vue -->
<!--
  「软件升级」面板（2026-09-25 新增）

  入口（三条，都归到这里）：
    ① 左侧树「其他 → 升级」（tab 15）；
    ② 原生菜单「关于 → 检查更新」（send 'show-update-check' → App.vue 切到本面板）；
    ③ 后台定时检查发现新版本 → App.vue 弹 UpdatePrompt，用户点「立即升级」→ 调本组件的 startUpgrade()。

  为什么做成**整页面板**而不是只有一个弹窗：
    升级失败时用户要能自己看现场（服务地址、安装形态、更新器是否在位、升级目录、更新器日志），
    这些是排障必需信息。弹窗只适合"发现新版本"这一瞬间的决策，不适合承载诊断。
    故：面板负责"全部信息 + 全部动作"，弹窗只负责"提醒 + 跳转"。

  安全边界：本组件**不做任何校验**，只调 preload 暴露的 IPC。
  验签、sha256 比对、进程退出全在主进程（见 electron/eleMain/update/updater.ts 顶部说明）。
-->
<template>
  <div class="update-center">
    <!-- 顶栏：状态点 + 标题 + 当前版本 + 操作 -->
    <div class="uc-topbar">
      <div class="uc-title">
        <span class="uc-dot" :class="dotClass"></span>
        <h5 class="uc-title-text">{{ $t('Update.Page.Title') }}</h5>
        <span v-if="self" class="uc-ver">v{{ self.version }}</span>
        <span v-if="remote?.mandatory" class="uc-badge uc-badge-red">
          {{ $t('Update.Page.MandatoryBadge') }}
        </span>
      </div>
      <div class="uc-tools">
        <button class="btn btn-primary btn-sm" :disabled="busy" @click="checkNow">
          {{ busy ? $t('Update.Page.Checking') : $t('Update.Settings.CheckNow') }}
        </button>
        <button class="btn btn-outline-secondary btn-sm" @click="openDir">
          {{ $t('Update.Settings.OpenDir') }}
        </button>
        <button class="btn btn-outline-secondary btn-sm" @click="toggleLog">
          {{ $t('Update.Settings.ViewLog') }}
        </button>
      </div>
    </div>

    <!-- 待应用升级包（免安装版离线路径：用户把固定名 zip 丢进安装根目录） -->
    <div v-if="info && info.hasPendingPackage && phase !== 'applying'" class="uc-banner uc-banner-warn">
      <div class="uc-banner-main">
        <strong>{{ $t('Update.Page.PendingTitle') }}</strong>
        <span class="uc-mono">TestSecScan-update.zip</span>
        <span v-if="!info.hasShaFile" class="uc-dim">
          {{ $t('Update.Page.NoShaHint', { file: 'TestSecScan-update.sha256.txt' }) }}
        </span>
      </div>
      <button class="btn btn-warning btn-sm" :disabled="busy" @click="applyPending">
        {{ $t('Update.Page.PendingApply') }}
      </button>
    </div>

    <!-- 失败现场（持久显示，直到下次成功） -->
    <div v-if="lastError" class="uc-banner uc-banner-error">
      <div class="uc-banner-main">
        <strong>{{ $t('Update.Page.ErrorTitle') }}</strong>
        <span class="uc-break">{{ lastError }}</span>
      </div>
      <button class="btn btn-outline-secondary btn-sm" @click="toggleLog">
        {{ $t('Update.Settings.ViewLog') }}
      </button>
    </div>

    <!-- 进度条：下载 / 校验 / 解压 / 应用 共用一个条，靠文案区分阶段 -->
    <div v-if="progress" class="uc-progress">
      <div class="uc-progress-head">
        <span>{{ progressLabel }}</span>
        <div class="uc-progress-actions">
          <span class="uc-mono">{{ progressText }}</span>
          <!-- 仅下载阶段可取消（2026-11-10）：校验/解压/应用已经开始写文件，中途取消会造成半套程序 -->
          <button
            v-if="canCancelDownload"
            class="btn btn-outline-secondary btn-sm"
            :disabled="cancelling"
            @click="cancelDownload"
          >
            {{ cancelling ? $t('Update.Page.Cancelling') : $t('Update.Page.CancelDownload') }}
          </button>
        </div>
      </div>
      <div class="uc-bar">
        <div class="uc-bar-fill" :style="{ width: progressPercent + '%' }"></div>
      </div>
    </div>

    <!-- 结论卡片 -->
    <div class="uc-card">
      <div class="uc-card-head">
        <span>{{ $t('Update.Page.Title') }}</span>
        <span v-if="checkedAt" class="uc-dim">{{ $t('Update.Settings.LastCheck') }}：{{ checkedAt }}</span>
      </div>
      <div class="uc-card-body">
        <!-- 检查中 -->
        <div v-if="phase === 'checking'" class="uc-center">
          <span class="uc-spinner"></span>
          <span>{{ $t('Update.Page.Checking') }}</span>
        </div>

        <!-- 发现新版本 -->
        <template v-else-if="result && result.status === 'update-available' && remote">
          <div class="uc-new">
            <div class="uc-new-head">
              <span class="uc-badge uc-badge-green">{{ $t('Update.Page.NewVersion') }}</span>
              <span class="uc-version-pair">
                {{ $t('Update.Dialog.VersionPair', { from: self?.version || '?', to: remote.version }) }}
              </span>
            </div>
            <div class="uc-new-meta">
              <span>{{ $t('Update.Dialog.Size') }}：{{ formatBytes(remote.size) }}</span>
              <span v-if="remote.releasedAt">
                {{ $t('Update.Page.ReleasedAt') }}：{{ formatTime(remote.releasedAt) }}
              </span>
              <span v-if="remote.minFromVersion">
                {{ $t('Update.Page.FromVersion') }}：{{ remote.minFromVersion }}
              </span>
            </div>
            <div v-if="result?.downloaded" class="uc-ready">{{ $t('Update.Page.DownloadReady') }}</div>
            <div v-if="remote.notes" class="uc-notes">
              <div class="uc-notes-title">{{ $t('Update.Dialog.Notes') }}</div>
              <pre class="uc-notes-body">{{ remote.notes }}</pre>
            </div>
            <div v-if="trustHint" class="uc-trust">{{ trustHint }}</div>
            <div class="uc-new-actions">
              <button class="btn btn-primary btn-sm" :disabled="busy" @click="startUpgrade">
                {{ $t('Update.Dialog.Now') }}
              </button>
              <!-- 「跳过此版本」已下架（2026-09-25，用户明确不需要）：跳过版本在设置页的
                   展示区块与本按钮一并移除；历史配置里已有的 skippedVersion 仍会以
                   「已跳过」状态显示，但不再产生新的跳过。 -->
            </div>
          </div>
        </template>

        <!-- 其他结论：已最新 / 已跳过 / 未配置 / 已停用 / 出错 -->
        <div v-else class="uc-status">
          <span class="uc-status-icon" :class="statusIconClass">{{ statusIcon }}</span>
          <div class="uc-status-text">
            <div class="uc-status-title">{{ statusTitle }}</div>
            <div v-if="statusDetail" class="uc-status-detail uc-break">{{ statusDetail }}</div>
          </div>
        </div>
      </div>
    </div>

    <!-- 运行环境（排障必需：服务地址、安装形态、更新器是否在位） -->
    <div class="uc-card">
      <div class="uc-card-head">{{ $t('Update.Page.Environment') }}</div>
      <div class="uc-card-body">
        <div class="uc-rows">
          <div v-for="row in envRows" :key="row.id" class="uc-row">
            <span class="uc-row-k">{{ row.label }}</span>
            <span class="uc-row-v" :class="{ 'uc-mono': row.mono, 'uc-warn-text': row.warn }">
              {{ row.value }}
            </span>
          </div>
        </div>
        <div class="uc-hint">{{ $t('Update.Page.AutoCheckHint') }}</div>
      </div>
    </div>

    <!-- 三端文件一致性（2026-09-25）：GUI 目录里的包 vs 各端自身文件的哈希 -->
    <div class="uc-card">
      <div class="uc-card-head">
        <span>{{ $t('Update.SelfPush.Title') }}</span>
        <span v-if="spCheckedAt" class="uc-dim">{{ $t('Update.Settings.LastCheck') }}：{{ spCheckedAt }}</span>
        <span v-else class="uc-dim">{{ $t('Update.SelfPush.NeverChecked') }}</span>
      </div>
      <div class="uc-card-body">
        <div class="uc-tools uc-tools-left">
          <button class="btn btn-primary btn-sm" :disabled="spBusy" @click="selfPushCheckNow">
            {{ spBusy ? $t('Update.SelfPush.Checking') : $t('Update.SelfPush.Check') }}
          </button>
          <button class="btn btn-outline-secondary btn-sm" @click="openLocalDir">
            {{ $t('Update.SelfPush.OpenDir') }}
          </button>
          <button class="btn btn-outline-secondary btn-sm" @click="fetchServiceUrls">
            {{ $t('Update.SelfPush.FromController') }}
          </button>
        </div>
        <div class="uc-hint">{{ $t('Update.SelfPush.Hint') }}</div>

        <div class="uc-rows">
          <div class="uc-row">
            <span class="uc-row-k">{{ $t('Update.SelfPush.LocalDir') }}</span>
            <span class="uc-row-v uc-mono uc-break">{{ spLocalDir }}</span>
          </div>
          <div class="uc-row">
            <span class="uc-row-k">{{ $t('Update.SelfPush.SearchDirs') }}</span>
            <span class="uc-row-v uc-mono uc-break">{{ spSearchDirs }}</span>
          </div>
          <div class="uc-row">
            <span class="uc-row-k">{{ $t('Update.Page.Server') }}</span>
            <span class="uc-row-v uc-mono" :class="{ 'uc-warn-text': !spVulnServiceUrl }">
              {{ spVulnServiceUrl || $t('Update.Dialog.NotConfigured') }}
            </span>
          </div>
        </div>

        <!-- 推送进度：逐片推送，进度按字节算（一个 40MB 的包 ≈ 80 片） -->
        <div v-if="spProgress" class="uc-progress uc-progress-inline">
          <div class="uc-progress-head">
            <span>{{ spProgress.component }}</span>
            <span class="uc-mono">
              {{ $t('Update.SelfPush.Pushing', { done: formatBytes(spProgress.sent), total: formatBytes(spProgress.total) }) }}
            </span>
          </div>
          <div class="uc-bar">
            <div class="uc-bar-fill" :style="{ width: spPercent + '%' }"></div>
          </div>
        </div>

        <table class="uc-sp-table">
          <thead>
          <tr>
            <th>{{ $t('Update.SelfPush.ColComponent') }}</th>
            <th>{{ $t('Update.SelfPush.ColLocal') }}</th>
            <th>{{ $t('Update.SelfPush.ColEnd') }}</th>
            <th>{{ $t('Update.SelfPush.ColStatus') }}</th>
            <th>{{ $t('Update.SelfPush.ColDetail') }}</th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="row in spRows" :key="row.id">
            <td>{{ row.component }}</td>
            <td class="uc-mono">{{ row.local }}</td>
            <td class="uc-mono">{{ row.end }}</td>
            <td>
              <span class="uc-badge" :class="spBadgeClass(row.status)">{{ spStatusLabel(row.status) }}</span>
            </td>
            <td class="uc-break uc-dim">{{ row.message }}</td>
          </tr>
          <tr v-if="spRows.length === 0">
            <td colspan="5" class="uc-dim">{{ $t('Update.SelfPush.NeverChecked') }}</td>
          </tr>
          </tbody>
        </table>

        <div v-if="spTargets" class="uc-hint">
          {{ $t('Update.SelfPush.TargetCount', { scanner: spTargets.scanner, aiagent: spTargets.aiagent }) }}
        </div>
      </div>
    </div>

    <!-- 更新器日志（按需展开） -->
    <div v-if="logOpen" class="uc-card">
      <div class="uc-card-head">
        <span>{{ $t('Update.Page.LogTitle') }}</span>
        <button class="btn btn-outline-secondary btn-sm" @click="reloadLog">
          {{ $t('Update.Page.Refresh') }}
        </button>
      </div>
      <div class="uc-card-body">
        <pre class="uc-log">{{ logText || $t('Update.Page.LogEmpty') }}</pre>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { $alert } from '@/components/js/utils/alert'

const { t } = useI18n()

/**
 * 把响应式代理**还原成普通对象**再交给 IPC。
 *
 * 为什么必须做（2026-11-05 实机报错）：`remote` 是 computed 从 ref 里取出来的，
 * Vue 会把它包成 Proxy；Electron 的 IPC 走结构化克隆，遇到 Proxy 直接抛
 * `An object could not be cloned.` —— 点「立即升级」必现，且错误信息完全指不到原因。
 * 升级包信息是纯数据（字符串/数字/布尔），JSON 往返既安全又便宜。
 */
function ipcPlain<T>(value: T): T {
  try {
    return JSON.parse(JSON.stringify(value)) as T
  } catch {
    return value
  }
}

/**
 * 面板阶段。用**单一状态机**而不是多个布尔量：
 * 「正在下载」与「发现新版本」不可能同时成立，用布尔量迟早会出现两个都亮或都不亮的组合。
 */
type Phase = 'idle' | 'checking' | 'result' | 'downloading' | 'staging' | 'applying'

const phase = ref<Phase>('idle')
const info = ref<any>(null)
const result = ref<any>(null)
const lastError = ref('')
const logOpen = ref(false)
const logText = ref('')
const checkedAt = ref('')
const trustHint = ref('')
/** 进度：[0,1] 的比例 + 文案；null 表示不显示进度条 */
const progress = ref<{ ratio: number; label: string; text: string } | null>(null)
/** 是否有真实下载在进行（决定是否显示「取消下载」；后台静默下载也算） */
const downloadActive = ref(false)
/** 取消请求已发出、等待主进程中断（防止连点） */
const cancelling = ref(false)
/**
 * 主进程取消错误前缀。
 * Electron IPC 只保留 Error.message（自定义 code 会被丢弃），所以只能按 message 判断。
 * 与 eleMain/update/cancel.ts 的 DOWNLOAD_CANCELLED_CODE 保持一致。
 */
const DOWNLOAD_CANCELLED_CODE = 'E_DOWNLOAD_CANCELLED'

const self = computed(() => info.value?.self || result.value?.self || null)
const remote = computed(() => result.value?.remote || null)
const busy = computed(() => ['checking', 'downloading', 'staging', 'applying'].includes(phase.value))

// ── 状态点 / 状态图标 ─────────────────────────────────────────

const dotClass = computed(() => {
  if (busy.value) return 'busy'
  if (lastError.value) return 'error'
  if (remote.value) return 'new'
  return 'idle'
})

const statusIcon = computed(() => {
  const s = result.value?.status
  if (s === 'update-available') return '↑'
  if (s === 'no-update') return '✓'
  if (s === 'skipped') return '–'
  if (s === 'error') return '!'
  return 'i'
})

const statusIconClass = computed(() => {
  const s = result.value?.status
  if (s === 'no-update') return 'ok'
  if (s === 'error') return 'err'
  return 'info'
})

const statusTitle = computed(() => {
  if (phase.value === 'checking') return t('Update.Page.Checking')
  const s = result.value?.status
  if (s === 'update-available') return t('Update.Dialog.Title')
  if (s === 'no-update') return t('Update.Dialog.NoUpdate')
  if (s === 'skipped') return t('Update.Page.SkippedBadge', { version: result.value?.remote?.version || '' })
  if (s === 'disabled') return t('Update.Dialog.Disabled')
  if (s === 'not-configured') return t('Update.Dialog.NotConfigured')
  if (s === 'error') return t('Update.Page.ErrorTitle')
  return t('Update.Page.Idle')
})

const statusDetail = computed(() => {
  const s = result.value?.status
  if (s === 'error') return result.value?.message || ''
  return ''
})

// ── 进度条文案与百分比 ────────────────────────────────────────

const progressLabel = computed(() => progress.value?.label || t('Update.Page.Progress.Waiting'))
const progressText = computed(() => progress.value?.text || '')
const progressPercent = computed(() => {
  const r = progress.value?.ratio ?? 0
  return Math.max(0, Math.min(100, Math.round(r * 100)))
})

/**
 * 能否取消下载。
 *
 * 只允许"下载中"取消：校验/解压/应用阶段已经在写文件，此时中断会留下半套程序，
 * 这正是升级最危险的失败形态（比重新下载一次严重得多）。
 */
const canCancelDownload = computed(() => downloadActive.value && phase.value !== 'applying')

/**
 * 取消下载（2026-11-10）。
 *
 * 主进程只中断传输并保留 `.part`，不删已下载内容；下次点「立即升级」会续传。
 * 取消事件统一由主进程的 `download-cancelled` 收尾（这里只负责发请求与兜底）。
 */
async function cancelDownload(): Promise<void> {
  if (!downloadActive.value || cancelling.value) return
  cancelling.value = true
  try {
    const r = await window.api?.updateCancelDownload()
    if (r && r.cancelled === false) {
      // 没有在跑的传输（例如恰好在点下前一刻完成）：静默收起进度条
      downloadActive.value = false
      progress.value = null
    }
  } catch (e: any) {
    $alert.error(t('Update.Page.ErrorTitle'), e?.message || String(e))
  } finally {
    cancelling.value = false
  }
}

// ── 运行环境行 ────────────────────────────────────────────────

const formLabel = computed(() => {
  const form = self.value?.form
  if (form === 'installer') return t('Update.Settings.InstallFormInstaller')
  if (form === 'portable') return t('Update.Settings.InstallFormPortable')
  return t('Update.Page.Unknown')
})

const formSourceLabel = computed(() => {
  const src = info.value?.self?.formSource
  if (src === 'install.json') return t('Update.Page.FormSourceInstallJson')
  if (src === 'uninstaller') return t('Update.Page.FormSourceUninstaller')
  if (src === 'default') return t('Update.Page.FormSourceDefault')
  return t('Update.Page.Unknown')
})

/**
 * 运行环境行。
 *
 * `id` 与 `label` 必须分开：`id` 是**稳定标识**（用于 v-for 的 :key），`label` 才是文案。
 * 为什么不拿译文当 :key —— 两个理由：
 *   ① 项目护栏（tests/i18nGuards.test.ts）把 `key: t(...)` 判为"数据型字段被翻译"，
 *      因为 key/type/status 这类字段通常是参与比较的数据，翻译后切语言必失配；
 *   ② 即便这里只是 :key，用译文的直接后果是**切换语言时整张表被判定为"全新节点"而全部重挂载**
 *      （并丢掉 DOM 状态），是真实可感知的问题。
 */
const envRows = computed<Array<{ id: string; label: string; value: string; mono?: boolean; warn?: boolean }>>(() => {
  const cfg = info.value?.config || {}
  const s = info.value?.self || {}
  const server = info.value?.effectiveServerUrl || ''
  return [
    { id: 'component', label: t('Update.Page.Component'), value: s.component || t('Update.Page.Unknown') },
    { id: 'version', label: t('Update.Page.Version'), value: s.version ? 'v' + s.version : t('Update.Page.Unknown') },
    { id: 'os', label: t('Update.Page.OS'), value: s.os || t('Update.Page.Unknown') },
    { id: 'arch', label: t('Update.Page.Arch'), value: s.arch || t('Update.Page.Unknown') },
    { id: 'form', label: t('Update.Page.Form'), value: formLabel.value },
    { id: 'form-source', label: t('Update.Page.FormSource'), value: formSourceLabel.value },
    {
      id: 'updater',
      label: t('Update.Page.Updater'),
      value: s.updaterReady ? t('Update.Settings.UpdaterReady') : t('Update.Settings.UpdaterMissing'),
      warn: !s.updaterReady,
    },
    {
      id: 'server',
      label: t('Update.Page.Server'),
      value: server || t('Update.Dialog.NotConfigured'),
      mono: true,
      warn: !server,
    },
    {
      id: 'transport',
      label: t('Update.Page.Transport'),
      value: cfg.useController !== false ? t('Update.Page.TransportController') : t('Update.Page.TransportDirect'),
    },
    {
      id: 'channel',
      label: t('Update.Page.Channel'),
      value: cfg.channel === 'beta' ? t('Update.Settings.ChannelBeta') : t('Update.Settings.ChannelStable'),
    },
    { id: 'update-dir', label: t('Update.Page.UpdateDir'), value: info.value?.updateDir || '', mono: true },
    {
      id: 'last-check',
      label: t('Update.Settings.LastCheck'),
      value: cfg.lastCheckAt ? formatTime(cfg.lastCheckAt) : t('Update.Page.Idle'),
    },
    { id: 'last-result', label: t('Update.Settings.LastResult'), value: cfg.lastResult || t('Update.Page.Idle') },
  ]
})

// ── 三端文件一致性（2026-09-25）────────────────────────────────
// 只做展示与触发：读文件/算哈希/分片推送全在主进程（见 eleMain/selfpush/scheduler.ts 的取舍）。

const spState = ref<any>(null)
const spBusy = ref(false)
/** 推送进度（主进程按片广播；一个 40MB 的包 ≈ 80 片） */
const spProgress = ref<{ component: string; sent: number; total: number } | null>(null)

const spCheckedAt = computed<string>(() => {
  const at = spState.value?.report?.at
  return at ? formatTime(String(at)) : ''
})
const spLocalDir = computed<string>(() => String(spState.value?.localDir || '—'))
const spSearchDirs = computed<string>(() => String(spState.value?.searchDirs || '—'))
const spVulnServiceUrl = computed<string>(() => String(spState.value?.vulnServiceUrl || ''))
const spTargets = computed<any>(() => spState.value?.nodeCounts || null)
const spPercent = computed<number>(() => {
  const p = spProgress.value
  if (!p || !p.total) return 0
  return Math.max(0, Math.min(100, Math.round((p.sent / p.total) * 100)))
})

/** 表格行。id 用稳定标识拼（**不能拿译文当 :key**：切语言会让整表重挂载） */
const spRows = computed<Array<{ id: string; component: string; local: string; end: string; status: string; message: string }>>(() => {
  const items: any[] = spState.value?.report?.items || []
  return items.map((it: any, i: number) => ({
    id: `${it.component || '?'}-${it.target || 'self'}-${i}`,
    component: String(it.component || '') +
      (it.targetName && it.targetName !== 'controller' ? `（${it.targetName}）` : ''),
    local: shortHash(String(it.localSha256 || '')),
    end: shortHash(String(it.endExeSha256 || '')),
    status: String(it.status || ''),
    message: String(it.message || ''),
  }))
})

/** 状态 → 文案键（映射表放脚本里，模板只用函数，避免把判断散在模板里） */
const SP_STATUS_KEY: Record<string, string> = {
  consistent: 'Update.SelfPush.StatusConsistent',
  pending: 'Update.SelfPush.StatusPending',
  pushed: 'Update.SelfPush.StatusPushed',
  'local-missing': 'Update.SelfPush.StatusLocalMissing',
  'os-mismatch': 'Update.SelfPush.StatusOsMismatch',
  // 多 GUI 版本优先级（2026-11-13）：本机版本低于集群最高 / 目标端比本机新 ⇒ 不分发
  'lower-version': 'Update.SelfPush.StatusLowerVersion',
  unreachable: 'Update.SelfPush.StatusUnreachable',
  disabled: 'Update.SelfPush.StatusDisabled',
  failed: 'Update.SelfPush.StatusFailed',
}

function spStatusLabel(status: string): string {
  return t(SP_STATUS_KEY[status] || 'Update.SelfPush.StatusFailed')
}

function spBadgeClass(status: string): string {
  if (status === 'consistent') return 'uc-badge-green'
  if (status === 'pushed' || status === 'pending') return 'uc-badge-blue'
  if (status === 'os-mismatch' || status === 'lower-version') return 'uc-badge-orange'
  if (status === 'local-missing' || status === 'disabled') return 'uc-badge-gray'
  return 'uc-badge-red'
}

/** 哈希只显示前 12 位（全长 64 位在表格里没法看；需要全量时看日志） */
function shortHash(hash: string): string {
  return hash ? hash.slice(0, 12) + '…' : '—'
}

async function loadSelfPush(): Promise<void> {
  try {
    spState.value = await window.api?.selfpushState()
  } catch (e: any) {
    console.warn('[UpdateCenter] 读取一致性状态失败:', e?.message || e)
  }
}

async function selfPushCheckNow(): Promise<void> {
  if (spBusy.value) return
  spBusy.value = true
  spProgress.value = null
  try {
    await window.api?.selfpushCheck()
    await loadSelfPush()
  } catch (e: any) {
    $alert.error(t('Update.Page.ErrorTitle'), e?.message || String(e))
  } finally {
    spBusy.value = false
    spProgress.value = null
  }
}

async function openLocalDir(): Promise<void> {
  try {
    await window.api?.selfpushOpenLocalDir()
  } catch (e: any) {
    $alert.error(t('Update.Page.ErrorTitle'), e?.message || String(e))
  }
}

/** 向控制器索取升级服务地址（此前该地址只能手填 —— 第二个需求的界面落点） */
async function fetchServiceUrls(): Promise<void> {
  try {
    const r = await window.api?.selfpushServiceUrls()
    // 同时刷新升级配置快照：effectiveServerUrl 是 updateGetConfig 算出来的，
    // 只刷新一致性状态会让「升级服务地址」一行继续显示"未配置"（用户以为没生效）。
    await Promise.all([loadSelfPush(), refresh()])
    if (r && r.VulnServiceUrl) {
      $alert.success(t('Update.SelfPush.Title'), t('Update.SelfPush.ServiceUrlGot', { url: r.VulnServiceUrl }))
    } else {
      $alert.warning(t('Update.SelfPush.Title'), t('Update.SelfPush.ServiceUrlFailed'))
    }
  } catch (e: any) {
    $alert.error(t('Update.Page.ErrorTitle'), e?.message || String(e))
  }
}

/** 一致性事件（进度/逐组件结果/完成） */
function onSelfPushEvent(e: any): void {
  if (!e || !e.type) return
  if (e.type === 'progress') {
    spProgress.value = { component: String(e.component || ''), sent: Number(e.sent) || 0, total: Number(e.total) || 0 }
    return
  }
  if (e.type === 'done' || e.type === 'component') {
    // 结果落进 spState（组件级事件只刷新报告快照，避免只显示"半张表"）
    if (e.type === 'done') {
      spProgress.value = null
      void loadSelfPush()
      const pushed = (e.report?.items || []).filter((i: any) => i.status === 'pushed').length
      if (pushed > 0) {
        $alert.info(t('Update.SelfPush.Title'), t('Update.SelfPush.StatusPushed') + ` × ${pushed}`)
      }
    }
    return
  }
  if (e.type === 'error') {
    spProgress.value = null
    $alert.error(t('Update.SelfPush.Title'), String(e.message || ''))
  }
}

// ── 格式化 ────────────────────────────────────────────────────

/** 字节数人性化（升级包从几十 MB 到几个 GB，必须带单位） */
function formatBytes(n: number): string {
  const v = Number(n) || 0
  if (v <= 0) return t('Update.Page.Unknown')
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let x = v
  while (x >= 1024 && i < units.length - 1) {
    x /= 1024
    i++
  }
  return (i === 0 ? String(x) : x.toFixed(x >= 100 ? 0 : 1)) + ' ' + units[i]
}

/** 时间显示成"本地可读"，空值返回空串由调用方决定兜底文案 */
function formatTime(iso: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const p = (n: number): string => (n < 10 ? '0' + n : String(n))
  return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate()) +
    ' ' + p(d.getHours()) + ':' + p(d.getMinutes())
}

// ── 数据加载 ──────────────────────────────────────────────────

/**
 * 合并「已下载」标记：同一版本的 check-result 不带 downloaded（它是下载前发出的），
 * 如果面板此前已收到 download-ready，不能被这次结果覆盖掉——否则文案会退回"还要等下载"。
 */
function withDownloadedFlag(next: any, prev: any): any {
  if (!next) return next
  if (prev?.downloaded && prev?.remote?.version && prev.remote.version === next?.remote?.version) {
    return { ...next, downloaded: true }
  }
  return next
}

async function refresh(): Promise<void> {
  try {
    info.value = await window.api?.updateGetConfig()
    checkedAt.value = info.value?.config?.lastCheckAt ? formatTime(info.value.config.lastCheckAt) : ''
  } catch (e: any) {
    lastError.value = e?.message || String(e)
  }
}

async function checkNow(): Promise<void> {
  if (busy.value) return
  lastError.value = ''
  trustHint.value = ''
  progress.value = null
  phase.value = 'checking'
  try {
    const r = await window.api?.updateCheck({ manual: true })
    result.value = withDownloadedFlag(r, result.value)
    phase.value = 'result'
    // 首次固化签名公钥时必须显式告知：这是 TOFU 唯一一次"需要用户核对"的机会
    if (r?.firstTrust) {
      trustHint.value = t('Update.Page.TrustFirst', { fingerprint: r.keyHash || '' })
    }
    if (r?.status === 'error') lastError.value = r.message || ''
  } catch (e: any) {
    lastError.value = e?.message || String(e)
    result.value = { status: 'error', message: lastError.value }
    phase.value = 'result'
  } finally {
    await refresh()
  }
}

/**
 * 下载并应用当前发现的新版本。
 * 由本面板的「立即升级」和 UpdatePrompt 的「立即升级」共同调用（defineExpose 暴露）。
 */
async function startUpgrade(): Promise<void> {
  if (busy.value) return
  // 关键：必须在 IPC 前去掉 Vue 的响应式 Proxy（否则报 An object could not be cloned）
  const pkg = ipcPlain(remote.value)
  if (!pkg) {
    $alert.warning(t('Update.Page.ErrorTitle'), t('Update.Page.Idle'))
    return
  }
  lastError.value = ''
  try {
    phase.value = 'downloading'
    progress.value = {
      ratio: 0,
      label: t('Update.Page.Progress.Download'),
      text: result.value?.downloaded
        ? t('Update.Page.DownloadReady')
        : t('Update.Dialog.Downloading', { name: pkg.fileName || '' }),
    }
    // 后台静默下载已完成时 ensureDownloaded（update:download）会立即返回本地路径，
    // 不会再重复下载几百 MB；未完成则在这里继续下载并展示进度。
    const dl = await window.api?.updateDownload(pkg)
    if (!dl?.path) throw new Error('下载未完成或未返回升级包路径')

    progress.value = { ratio: 1, label: t('Update.Page.Progress.Verify'), text: pkg.sha256 || '' }
    phase.value = 'applying'
    // 三种形态的文案必须区分（2026-11-13）：
    //   安装版      → 先安装，装完由新版本 GUI 核对三端 hash 再分发（此时还没到"下发"阶段）
    //   免安装+控制器 → 控制器正在把包推给各节点，全部就绪后才允许本机重启
    //   其它        → 直接应用
    progress.value = pkg.form === 'installer'
      ? { ratio: 1, label: t('Update.Page.InstallerApplying'), text: pkg.version || '' }
      : pkg.viaController
        ? { ratio: 1, label: t('Update.Page.ControllerBatch'), text: pkg.version || '' }
        : { ratio: 1, label: t('Update.Page.Progress.Apply'), text: pkg.version || '' }
    // 这一步之后主进程会自己退出（免安装版交给更新器、安装版交给安装器）
    await window.api?.updateApply(pkg, dl.path)
  } catch (e: any) {
    const msg = e?.message || String(e)
    downloadActive.value = false
    // 用户主动取消：不是失败，不弹错误框，不把原因写进"失败现场"
    if (msg.includes(DOWNLOAD_CANCELLED_CODE)) {
      phase.value = 'result'
      progress.value = {
        ratio: 0,
        label: t('Update.Page.DownloadCancelled'),
        text: t('Update.Page.CancelledHint'),
      }
      return
    }
    lastError.value = msg
    phase.value = 'result'
    progress.value = null
    $alert.error(t('Update.Page.ErrorTitle'), msg)
  }
}

/** 应用「已放在安装根目录的固定名 zip」（离线升级路径） */
async function applyPending(): Promise<void> {
  if (busy.value) return
  lastError.value = ''
  phase.value = 'staging'
  progress.value = { ratio: 0, label: t('Update.Page.Progress.Stage'), text: '' }
  try {
    const r = await window.api?.updateApplyPending()
    if (r?.status === 'error') {
      lastError.value = r.message || ''
      phase.value = 'result'
      progress.value = null
      $alert.error(t('Update.Page.ErrorTitle'), lastError.value)
      return
    }
    if (r?.quitting) {
      progress.value = { ratio: 1, label: t('Update.Page.Progress.Apply'), text: '' }
      phase.value = 'applying'
      return
    }
    // 没进入升级（例如包体校验未通过后返回 none）——不谎报成功
    phase.value = 'result'
    progress.value = null
    await refresh()
  } catch (e: any) {
    lastError.value = e?.message || String(e)
    phase.value = 'result'
    progress.value = null
    $alert.error(t('Update.Page.ErrorTitle'), lastError.value)
  }
}

async function openDir(): Promise<void> {
  try {
    await window.api?.updateOpenDir()
  } catch (e: any) {
    $alert.error(t('Update.Page.ErrorTitle'), e?.message || String(e))
  }
}

async function toggleLog(): Promise<void> {
  logOpen.value = !logOpen.value
  if (logOpen.value) await reloadLog()
}

async function reloadLog(): Promise<void> {
  try {
    logText.value = await window.api?.updateUpdaterLog()
  } catch (e: any) {
    logText.value = e?.message || String(e)
  }
}

// ── 主进程事件 ────────────────────────────────────────────────

let offEvent: (() => void) | null = null
/** 一致性核对事件的取消订阅（不在卸载时取消会叠加监听） */
let offSelfPush: (() => void) | null = null

function onEvent(e: any): void {
  if (!e || !e.type) return
  if (e.type === 'download-progress') {
    downloadActive.value = true
    cancelling.value = false
    const total = Number(e.total) || 0
    progress.value = {
      ratio: total > 0 ? Number(e.received) / total : 0,
      label: t('Update.Page.Progress.Download'),
      text: t('Update.Dialog.Progress', {
        done: formatBytes(e.received),
        total: total > 0 ? formatBytes(total) : '?',
      }),
    }
    return
  }
  if (e.type === 'download-done') {
    downloadActive.value = false
    cancelling.value = false
    progress.value = { ratio: 1, label: t('Update.Page.Progress.Verify'), text: e.sha256 || '' }
    return
  }
  if (e.type === 'download-cancelled') {
    // 取消是正常操作：收起下载进度，保留版本卡片（用户可随时重新点「立即升级」续传）
    downloadActive.value = false
    cancelling.value = false
    if (phase.value !== 'applying') phase.value = 'result'
    progress.value = {
      ratio: 0,
      label: t('Update.Page.DownloadCancelled'),
      text: t('Update.Page.CancelledHint'),
    }
    return
  }
  if (e.type === 'download-ready') {
    // 后台静默下载完成：把结论同步到面板，并明确告诉用户"包已就绪"
    downloadActive.value = false
    cancelling.value = false
    if (e.result?.status === 'update-available') {
      result.value = e.result
      if (phase.value !== 'applying') phase.value = 'result'
      progress.value = null
    }
    return
  }
  if (e.type === 'stage-progress') {
    const total = Number(e.total) || 0
    progress.value = {
      ratio: total > 0 ? Number(e.written) / total : 0,
      label: t('Update.Page.Progress.Stage'),
      text: e.current || '',
    }
    return
  }
  if (e.type === 'applying') {
    phase.value = 'applying'
    progress.value = { ratio: 1, label: t('Update.Page.Progress.Apply'), text: e.version || '' }
    return
  }
  if (e.type === 'error') {
    // check 阶段的错误同时会以 result 返回；这里只处理下载/应用/启动阶段
    if (e.stage !== 'check') {
      if (e.stage === 'download') {
        downloadActive.value = false
        cancelling.value = false
      }
      lastError.value = e.message || ''
      progress.value = null
      if (phase.value !== 'result') phase.value = 'result'
    }
    return
  }
  if (e.type === 'check-result') {
    // 后台检查（manual 为空/false）发现新版本：把结论同步到面板，但不抢焦点
    if (e.result?.status === 'update-available') {
      result.value = withDownloadedFlag(e.result, result.value)
      if (phase.value !== 'applying') phase.value = 'result'
    }
    return
  }
}

onMounted(async () => {
  await refresh()
  await loadSelfPush()
  try {
    const off = window.api?.onUpdateEvent(onEvent)
    offEvent = typeof off === 'function' ? off : null
  } catch { /* 事件不可用时面板仍可手动操作 */ }
  try {
    const offSp = window.api?.onSelfPushEvent(onSelfPushEvent)
    offSelfPush = typeof offSp === 'function' ? offSp : null
  } catch { /* 同上 */ }
})

onUnmounted(() => {
  if (offEvent) offEvent()
  if (offSelfPush) offSelfPush()
})

/**
 * 供 App.vue / UpdatePrompt 调用：
 *   - startUpgrade()：下载并应用后台检查发现的新版本（免安装版/安装版分别走各自路径）
 */
defineExpose({ startUpgrade, checkNow, refresh })
</script>

<style scoped>
/* 提高特异性夺回滚动权：App.vue 的 `.app-content-panel > *`（scoped 同特异性且后注入）
   会以 overflow:hidden 覆盖同特异性的 overflow-y:auto（内容超面板即被无声裁切，
   实测「升级」页被裁 256px） */
.update-center,
.app-content-panel > .update-center {
  display: flex;
  flex-direction: column;
  gap: 10px;
  height: 100%;
  padding: 14px 16px;
  overflow-y: auto;
  background: #f6f8fb;
}

/* ── 顶栏 ─────────────────────────────────────────────────── */
.uc-topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.uc-title { display: flex; align-items: center; gap: 8px; min-width: 0; }

.uc-title-text {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: #1e293b;
}

.uc-ver {
  padding: 1px 9px;
  font-family: Consolas, Menlo, Monaco, monospace;
  font-size: 12px;
  font-weight: 600;
  color: #0f766e;
  border: 1px solid #a7f3d0;
  border-radius: 999px;
  background: #ecfdf5;
}

.uc-dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: #94a3b8;
  box-shadow: 0 0 0 3px rgba(148, 163, 184, 0.18);
}
.uc-dot.busy { background: #2563eb; box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.18); }
.uc-dot.new { background: #16a34a; box-shadow: 0 0 0 3px rgba(22, 163, 74, 0.18); }
.uc-dot.error { background: #dc2626; box-shadow: 0 0 0 3px rgba(220, 38, 38, 0.18); }

.uc-tools { display: flex; gap: 8px; flex-shrink: 0; }

/* ── 横幅 ─────────────────────────────────────────────────── */
.uc-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #ffffff;
}
.uc-banner-warn { border-color: #fcd34d; background: #fffbeb; }
.uc-banner-error { border-color: #fca5a5; background: #fef2f2; }

.uc-banner-main { display: flex; align-items: center; gap: 10px; min-width: 0; flex-wrap: wrap; }
.uc-banner-main strong { font-size: 13px; color: #92400e; }
.uc-banner-error .uc-banner-main strong { color: #991b1b; }

/* ── 进度条 ───────────────────────────────────────────────── */
.uc-progress {
  padding: 10px 14px;
  border: 1px solid #bfdbfe;
  border-radius: 8px;
  background: #eff6ff;
}
.uc-progress-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 7px;
  font-size: 12.5px;
  color: #1e40af;
}

/* 右侧：进度文字 + 「取消下载」按钮（2026-11-10） */
.uc-progress-actions {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 10px;
}
.uc-bar {
  height: 7px;
  overflow: hidden;
  border-radius: 999px;
  background: #dbeafe;
}
.uc-bar-fill {
  height: 100%;
  border-radius: 999px;
  background: linear-gradient(90deg, #2563eb, #0ea5e9);
  transition: width 0.2s ease;
}

/* ── 卡片 ─────────────────────────────────────────────────── */
.uc-card {
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #ffffff;
}

.uc-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 9px 14px;
  font-size: 13px;
  font-weight: 600;
  color: #1e40af;
  border-bottom: 1px solid #eef2f7;
  background: #fbfdff;
}

.uc-card-body { padding: 12px 14px; }

/* ── 新版本卡片 ───────────────────────────────────────────── */
.uc-new-head { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.uc-version-pair {
  font-family: Consolas, Menlo, Monaco, monospace;
  font-size: 13px;
  font-weight: 600;
  color: #0f172a;
}

.uc-new-meta {
  display: flex;
  gap: 16px;
  flex-wrap: wrap;
  margin-top: 8px;
  font-size: 12.5px;
  color: #64748b;
}

.uc-notes { margin-top: 10px; }
.uc-notes-title { margin-bottom: 5px; font-size: 12.5px; font-weight: 600; color: #334155; }
.uc-notes-body {
  max-height: 190px;
  margin: 0;
  padding: 9px 11px;
  overflow-y: auto;
  font-family: inherit;
  font-size: 12.5px;
  line-height: 1.7;
  color: #475569;
  white-space: pre-wrap;
  word-break: break-word;
  border: 1px solid #eef2f7;
  border-radius: 6px;
  background: #f8fafc;
}

.uc-trust {
  margin-top: 9px;
  padding: 7px 11px;
  font-size: 12px;
  color: #92400e;
  border: 1px solid #fcd34d;
  border-radius: 6px;
  background: #fffbeb;
}

/* 后台静默下载完成：绿色提示，与"还需等待下载"明确区分 */
.uc-ready {
  margin-top: 9px;
  padding: 7px 11px;
  font-size: 12px;
  color: #15803d;
  border: 1px solid #86efac;
  border-radius: 6px;
  background: #ecfdf5;
}

.uc-new-actions { display: flex; gap: 8px; margin-top: 12px; }

/* ── 其他结论 ─────────────────────────────────────────────── */
.uc-center {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 18px 0;
  font-size: 13px;
  color: #475569;
}

.uc-spinner {
  width: 16px;
  height: 16px;
  border: 2px solid #bfdbfe;
  border-top-color: #2563eb;
  border-radius: 50%;
  animation: uc-spin 0.8s linear infinite;
}
@keyframes uc-spin { to { transform: rotate(360deg); } }

.uc-status { display: flex; align-items: flex-start; gap: 11px; padding: 4px 0; }

.uc-status-icon {
  flex-shrink: 0;
  width: 26px;
  height: 26px;
  font-size: 14px;
  font-weight: 700;
  line-height: 26px;
  text-align: center;
  color: #1d4ed8;
  border-radius: 50%;
  background: #dbeafe;
}
.uc-status-icon.ok { color: #15803d; background: #dcfce7; }
.uc-status-icon.err { color: #b91c1c; background: #fee2e2; }

.uc-status-title { font-size: 13.5px; font-weight: 600; color: #1e293b; }
.uc-status-detail { margin-top: 4px; font-size: 12.5px; color: #64748b; }

/* ── 环境表 ───────────────────────────────────────────────── */
.uc-rows { display: grid; gap: 6px; }

.uc-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  padding: 6px 10px;
  border-radius: 6px;
  background: #f8fafc;
}

.uc-row-k { flex-shrink: 0; font-size: 12.5px; color: #64748b; }
.uc-row-v {
  min-width: 0;
  font-size: 12.5px;
  color: #1e293b;
  text-align: right;
  word-break: break-all;
}

.uc-hint { margin-top: 9px; font-size: 12px; color: #94a3b8; }

/* ── 日志 ─────────────────────────────────────────────────── */
.uc-log {
  max-height: 260px;
  margin: 0;
  overflow: auto;
  font-family: Consolas, Menlo, Monaco, monospace;
  font-size: 12px;
  line-height: 1.6;
  color: #334155;
  white-space: pre-wrap;
  word-break: break-all;
}

/* ── 通用小件 ─────────────────────────────────────────────── */
.uc-badge {
  padding: 1px 8px;
  font-size: 11.5px;
  font-weight: 600;
  border-radius: 999px;
  white-space: nowrap;
}
.uc-badge-red { color: #b91c1c; border: 1px solid #fca5a5; background: #fee2e2; }
.uc-badge-green { color: #15803d; border: 1px solid #86efac; background: #dcfce7; }
.uc-badge-blue { color: #1d4ed8; border: 1px solid #93c5fd; background: #dbeafe; }
.uc-badge-orange { color: #b45309; border: 1px solid #fdba74; background: #ffedd5; }
.uc-badge-gray { color: #475569; border: 1px solid #cbd5e1; background: #f1f5f9; }

/* 三端一致性（2026-09-25）：按钮组靠左（顶栏那份靠右），表格紧凑以便一行放下 5 列 */
.uc-tools-left { justify-content: flex-start; }
.uc-progress-inline { margin-top: 10px; }

.uc-sp-table {
  width: 100%;
  margin-top: 10px;
  border-collapse: collapse;
  font-size: 12.5px;
}

.uc-sp-table th {
  padding: 6px 8px;
  font-size: 12px;
  font-weight: 600;
  color: #475569;
  text-align: left;
  border-bottom: 1px solid #e2e8f0;
  background: #f8fafc;
}

.uc-sp-table td {
  padding: 6px 8px;
  color: #1e293b;
  vertical-align: top;
  border-bottom: 1px solid #f1f5f9;
}

.uc-sp-table tbody tr:last-child td { border-bottom: none; }

.uc-mono { font-family: Consolas, Menlo, Monaco, monospace; font-size: 12px; color: #475569; }
.uc-dim { font-size: 12px; color: #94a3b8; }
.uc-warn-text { color: #b45309; }
.uc-break { word-break: break-all; white-space: pre-wrap; }
.uc-ellipsis { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 420px; }
</style>
