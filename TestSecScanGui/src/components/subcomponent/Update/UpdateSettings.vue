<!-- src/components/subcomponent/Update/UpdateSettings.vue -->
<!--
  设置页「升级」子页（2026-09-25 新增；2026-09-25 按用户反馈重排）

  与 `UpdateCenter.vue`（tab 15）的分工：
    - 本页只管**配置**：自动检查、渠道、服务地址、代理、自动下载/安装、校验策略；
    - 面板管**状态与动作**：当前版本、检查结果、下载进度、立即升级、更新器日志。
  两者都读写同一份 `GuiConfig/config.yaml` 的 `config.Update.*`，
  但**都不自己抠 YAML 字符串**——一律经 preload 的 `updateSaveConfig`（主进程白名单过滤）。

  2026-09-25 用户反馈修复（本轮）：
    ① 样式自足：此前依赖 ScanSetting.css（**scoped**，作用不到本子组件），导致
      .form-control/.settings-card/.form-check 全部裸奔——输入框用了全局 ui-base.css 的
      Bootstrap 规格（高约 38px/16px 字）显得太高、卡片标题退化为浏览器默认 h6（字非常小）。
      现在本组件自带 scoped 样式，与设置页其他页签同规格（28px 输入框、13px 字）。
    ② 所有勾选框改为「框 + 文字同行紧挨」：此前「忽略服务端证书错误」「校验值缺失时拒绝升级」
      是"左标签 + 右侧孤框"，autoDownload 的框错贴 AutoInstall 文案、autoInstall 的框没文字。
    ③ 「已跳过的版本」整卡下架（用户明确不需要）；「跳过此版本」按钮也一并从升级面板移除。
    ④ 升级服务地址：默认从控制器下发的反连平台根地址自动写入配置（main.ts onServiceUrls），
      用户手改过则永不自动覆盖；提示文案同步更新。
-->
<template>
  <div class="update-settings">
    <!-- 自动检查 -->
    <div class="settings-card us-card-gap">
      <h6 class="settings-card-header">{{ $t('Update.Settings.Title') }}</h6>
      <div class="settings-card-body">
        <div class="us-field">
          <input class="us-check-input" type="checkbox" id="updateEnable" v-model="form.enable">
          <label class="us-check-label" for="updateEnable">{{ $t('Update.Settings.Enable') }}</label>
        </div>

        <div class="us-field">
          <input
            class="us-check-input"
            type="checkbox"
            id="updateCheckOnStartup"
            :disabled="!form.enable"
            v-model="form.checkOnStartup"
          >
          <label class="us-check-label" for="updateCheckOnStartup">{{ $t('Update.Settings.CheckOnStartup') }}</label>
          <input
            type="number"
            class="form-control us-num"
            min="0"
            max="3600"
            :title="$t('Update.Settings.StartupDelay')"
            :disabled="!form.enable || !form.checkOnStartup"
            v-model.number="form.startupDelaySeconds"
          >
          <span class="us-unit">{{ $t('Update.Settings.StartupDelay') }}</span>
        </div>

        <div class="us-field">
          <label class="us-label">{{ $t('Update.Settings.Interval') }}</label>
          <input
            type="number"
            class="form-control us-num"
            min="0"
            :disabled="!form.enable"
            v-model.number="form.checkIntervalMinutes"
          >
        </div>

        <div class="us-field">
          <input
            class="us-check-input"
            type="checkbox"
            id="updateAutoDownload"
            :disabled="!form.enable"
            v-model="form.autoDownload"
          >
          <label class="us-check-label" for="updateAutoDownload">{{ $t('Update.Settings.AutoDownload') }}</label>
        </div>
        <small class="us-hint">{{ $t('Update.Settings.AutoDownloadHint') }}</small>

        <div class="us-field">
          <input
            class="us-check-input"
            type="checkbox"
            id="updateAutoInstall"
            :disabled="!form.enable || !form.autoDownload"
            v-model="form.autoInstall"
          >
          <label class="us-check-label" for="updateAutoInstall">{{ $t('Update.Settings.AutoInstall') }}</label>
        </div>
      </div>
    </div>

    <!-- 升级服务 -->
    <div class="settings-card us-card-gap">
      <h6 class="settings-card-header">{{ $t('Update.Page.Server') }}</h6>
      <div class="settings-card-body">
        <div class="us-field">
          <label class="us-label">{{ $t('Update.Settings.Channel') }}</label>
          <select class="form-select us-grow" :disabled="!form.enable" v-model="form.channel">
            <option value="stable">{{ $t('Update.Settings.ChannelStable') }}</option>
            <option value="beta">{{ $t('Update.Settings.ChannelBeta') }}</option>
          </select>
        </div>

        <div class="us-field">
          <label class="us-label">{{ $t('Update.Page.Server') }}</label>
          <input
            type="text"
            class="form-control us-grow"
            :disabled="!form.enable"
            :placeholder="'https://…'"
            v-model.trim="form.serverUrl"
          >
        </div>
        <small class="us-hint">{{ $t('Update.Settings.ServerUrlHint') }}</small>
        <!-- 实际生效值显式画出来：配置为空时会向控制器索取，否则用户会以为没配就不生效 -->
        <div class="us-kv">
          <span class="us-k">{{ $t('Update.Page.Server') }}</span>
          <span class="us-v us-mono" :class="{ 'us-warn-text': !effectiveServerUrl }">
            {{ effectiveServerUrl || $t('Update.Dialog.NotConfigured') }}
          </span>
        </div>

        <div class="us-field">
          <input class="us-check-input" type="checkbox" id="updateUseController"
                 :disabled="!form.enable" v-model="form.useController">
          <label class="us-check-label" for="updateUseController">{{ $t('Update.Settings.UseController') }}</label>
        </div>
        <small class="us-hint">{{ $t('Update.Settings.UseControllerHint') }}</small>

        <div class="us-field">
          <input class="us-check-input" type="checkbox" id="updateFallbackDirect"
                 :disabled="!form.enable || !form.useController" v-model="form.fallbackDirect">
          <label class="us-check-label" for="updateFallbackDirect">{{ $t('Update.Settings.FallbackDirect') }}</label>
        </div>

        <div class="us-field">
          <label class="us-label">{{ $t('Update.Settings.ProxyUrl') }}</label>
          <input
            type="text"
            class="form-control us-grow"
            :disabled="!form.enable"
            placeholder="http://127.0.0.1:8080"
            v-model.trim="form.proxyUrl"
          >
        </div>

        <div class="us-field">
          <input
            class="us-check-input"
            type="checkbox"
            id="updateIgnoreCert"
            :disabled="!form.enable"
            v-model="form.ignoreCertErrors"
          >
          <label class="us-check-label" for="updateIgnoreCert">{{ $t('Update.Settings.IgnoreCertErrors') }}</label>
        </div>

        <div class="us-field">
          <input
            class="us-check-input"
            type="checkbox"
            id="updateRequireSha256"
            :disabled="!form.enable"
            v-model="form.requireSha256"
          >
          <label class="us-check-label" for="updateRequireSha256">{{ $t('Update.Settings.RequireSha256') }}</label>
        </div>
      </div>
    </div>

    <!-- 运行环境（只读；排障时让用户能直接从截图里看到关键信息） -->
    <div class="settings-card us-card-gap">
      <h6 class="settings-card-header settings-card-header--flex">
        <span class="settings-card-header-title">{{ $t('Update.Page.Environment') }}</span>
        <span class="settings-card-header-actions">
          <button class="btn btn-outline-secondary btn-sm" @click="openDir">
            {{ $t('Update.Settings.OpenDir') }}
          </button>
          <button class="btn btn-outline-secondary btn-sm" @click="reload">
            {{ $t('Update.Page.Refresh') }}
          </button>
        </span>
      </h6>
      <div class="settings-card-body">
        <div class="us-kv" v-for="row in envRows" :key="row.id">
          <span class="us-k">{{ row.label }}</span>
          <span class="us-v us-mono" :class="{ 'us-warn-text': row.warn }">{{ row.value }}</span>
        </div>
      </div>
    </div>

    <!-- 三端一致性核对（2026-09-25）：GUI 目录里的包 vs 各端自身文件的哈希 -->
    <div class="settings-card us-card-gap">
      <h6 class="settings-card-header settings-card-header--flex">
        <span class="settings-card-header-title">{{ $t('Update.SelfPush.SettingsTitle') }}</span>
        <span class="settings-card-header-actions">
          <button class="btn btn-outline-secondary btn-sm" @click="openLocalDir">
            {{ $t('Update.SelfPush.OpenDir') }}
          </button>
        </span>
      </h6>
      <div class="settings-card-body">
        <div class="us-field">
          <input class="us-check-input" type="checkbox" id="spEnable" v-model="spForm.enable">
          <label class="us-check-label" for="spEnable">{{ $t('Update.SelfPush.SettingsEnable') }}</label>
        </div>

        <div class="us-field">
          <label class="us-label">{{ $t('Update.SelfPush.SettingsFirstDelay') }}</label>
          <input type="number" class="form-control us-num" min="0" max="1440"
                 :disabled="!spForm.enable" v-model.number="spForm.firstDelayMinutes">
        </div>

        <div class="us-field">
          <label class="us-label">{{ $t('Update.SelfPush.SettingsInterval') }}</label>
          <input type="number" class="form-control us-num" min="0"
                 :disabled="!spForm.enable" v-model.number="spForm.intervalMinutes">
        </div>

        <div class="us-field">
          <input class="us-check-input" type="checkbox" id="spAutoPush"
                 :disabled="!spForm.enable" v-model="spForm.autoPush">
          <label class="us-check-label" for="spAutoPush">{{ $t('Update.SelfPush.SettingsAutoPush') }}</label>
        </div>

        <div class="us-field">
          <label class="us-label">{{ $t('Update.SelfPush.SettingsLocalDir') }}</label>
          <input type="text" class="form-control us-grow" :disabled="!spForm.enable"
                 placeholder="go_backend" v-model.trim="spForm.localPackageDir">
        </div>
        <!-- 实际生效的目录必须显示出来：留空时是自动探测的，用户否则不知道 GUI 到底读哪 -->
        <div class="us-kv">
          <span class="us-k">{{ $t('Update.SelfPush.LocalDir') }}</span>
          <span class="us-v us-mono">{{ spLocalDir || '—' }}</span>
        </div>
        <div class="us-kv">
          <span class="us-k">{{ $t('Update.SelfPush.SearchDirs') }}</span>
          <span class="us-v us-mono">{{ spSearchDirs || '—' }}</span>
        </div>
        <div class="us-kv">
          <span class="us-k">{{ $t('Update.Page.Server') }}</span>
          <span class="us-v us-mono" :class="{ 'us-warn-text': !spVulnServiceUrl }">
            {{ spVulnServiceUrl || $t('Update.Dialog.NotConfigured') }}
          </span>
        </div>
        <div class="us-field us-actions-inline">
          <button class="btn btn-outline-secondary btn-sm" @click="fetchServiceUrls">
            {{ $t('Update.SelfPush.FromController') }}
          </button>
          <button class="btn btn-primary btn-sm" :disabled="spSaving" @click="saveSelfPush">
            {{ $t('Update.Page.Save') }}
          </button>
        </div>
      </div>
    </div>

    <!-- 保存 -->
    <div class="us-actions">
      <button class="btn btn-primary" :disabled="saving" @click="save">
        {{ $t('Update.Page.Save') }}
      </button>
      <span v-if="dirty" class="us-dirty" :title="$t('Update.Page.Refresh')">●</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { $alert } from '@/components/js/utils/alert'

const { t } = useI18n()

/**
 * 表单只保留「用户可改」的键：
 * lastCheckAt / lastResult 由升级模块自己维护，这里只读展示，
 * 避免用户手改造成「上次结果」与事实不符。
 * skippedVersion（2026-09-25）：「跳过版本」功能已按用户要求整体下架，表单不再出现。
 */
const form = reactive({
  enable: true,
  checkOnStartup: true,
  startupDelaySeconds: 30,
  checkIntervalMinutes: 720,
  autoDownload: true,
  autoInstall: false,
  useController: true,
  fallbackDirect: true,
  channel: 'stable',
  serverUrl: '',
  proxyUrl: '',
  ignoreCertErrors: true,
  requireSha256: true,
})

const info = ref<any>(null)
const saving = ref(false)
/** 与打开时的快照比对，用于提示"有未保存改动" */
const snapshot = ref('')

// ── 三端一致性核对（2026-09-25）────────────────────────────────
// 与升级配置**分开保存**（走 selfpushSaveConfig 白名单 IPC）：两套配置的改动频率与
// 生效时机不同（升级配置改完下次检查生效；一致性核对是定时任务），混在一个保存按钮里
// 会让"我只改了核对间隔，怎么把升级也重配了"这种疑问出现。
const spForm = reactive({
  enable: true,
  firstDelayMinutes: 10,
  intervalMinutes: 0,
  autoPush: true,
  localPackageDir: '',
})
const spSaving = ref(false)
const spState = ref<any>(null)

const spLocalDir = computed<string>(() => String(spState.value?.localDir || ''))
const spSearchDirs = computed<string>(() => String(spState.value?.searchDirs || ''))
const spVulnServiceUrl = computed<string>(() => String(spState.value?.vulnServiceUrl || ''))

const effectiveServerUrl = computed(() => info.value?.effectiveServerUrl || '')
const dirty = computed(() => snapshot.value !== JSON.stringify(form))

/**
 * 运行环境行。
 *
 * `id`（稳定标识）与 `label`（文案）必须分开：拿译文当 v-for 的 :key，
 * 切语言时整表会被判定为"全新节点"而全部重挂载；而且项目护栏
 * （tests/i18nGuards.test.ts）把 `key: t(...)` 判为"数据型字段被翻译"。
 */
const envRows = computed<Array<{ id: string; label: string; value: string; warn?: boolean }>>(() => {
  const s = info.value?.self || {}
  const cfg = info.value?.config || {}
  const formLabel = s.form === 'installer'
    ? t('Update.Settings.InstallFormInstaller')
    : t('Update.Settings.InstallFormPortable')
  return [
    { id: 'version', label: t('Update.Page.Version'), value: s.version ? 'v' + s.version : t('Update.Page.Unknown') },
    { id: 'platform', label: t('Update.Page.OS'), value: (s.os || '?') + ' / ' + (s.arch || '?') },
    { id: 'form', label: t('Update.Page.Form'), value: formLabel },
    {
      id: 'updater',
      label: t('Update.Page.Updater'),
      value: s.updaterReady ? t('Update.Settings.UpdaterReady') : t('Update.Settings.UpdaterMissing'),
      warn: !s.updaterReady,
    },
    { id: 'update-dir', label: t('Update.Page.UpdateDir'), value: info.value?.updateDir || '' },
    {
      id: 'last-check',
      label: t('Update.Settings.LastCheck'),
      value: cfg.lastCheckAt ? formatTime(cfg.lastCheckAt) : t('Update.Page.Idle'),
    },
    { id: 'last-result', label: t('Update.Settings.LastResult'), value: cfg.lastResult || t('Update.Page.Idle') },
  ]
})

function formatTime(iso: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const p = (n: number): string => (n < 10 ? '0' + n : String(n))
  return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate()) +
    ' ' + p(d.getHours()) + ':' + p(d.getMinutes())
}

function applyConfig(cfg: any): void {
  if (!cfg) return
  form.enable = cfg.enable !== false
  form.checkOnStartup = cfg.checkOnStartup !== false
  form.startupDelaySeconds = Number(cfg.startupDelaySeconds) || 0
  form.checkIntervalMinutes = Number(cfg.checkIntervalMinutes) || 0
  form.autoDownload = !!cfg.autoDownload
  form.autoInstall = !!cfg.autoInstall
  form.useController = cfg.useController !== false
  form.fallbackDirect = cfg.fallbackDirect !== false
  form.channel = cfg.channel === 'beta' ? 'beta' : 'stable'
  form.serverUrl = cfg.serverUrl || ''
  form.proxyUrl = cfg.proxyUrl || ''
  form.ignoreCertErrors = cfg.ignoreCertErrors !== false
  form.requireSha256 = cfg.requireSha256 !== false
  snapshot.value = JSON.stringify(form)
}

async function reload(): Promise<void> {
  try {
    info.value = await window.api?.updateGetConfig()
    applyConfig(info.value?.config)
  } catch (e: any) {
    $alert.error(t('Update.Page.ErrorTitle'), e?.message || String(e))
  }
  await reloadSelfPush()
}

/** 只刷新只读快照（不覆盖表单里未保存的改动） */
async function refreshInfo(): Promise<void> {
  try {
    info.value = await window.api?.updateGetConfig()
  } catch { /* 快照刷新失败不影响当前编辑 */ }
}

/** 读取一致性核对配置与状态（与升级配置一起刷新，避免两处状态不一致） */
async function reloadSelfPush(): Promise<void> {
  try {
    const st = await window.api?.selfpushState()
    spState.value = st
    const cfg = st?.config || {}
    spForm.enable = cfg.enable !== false
    spForm.firstDelayMinutes = Number(cfg.firstDelayMinutes) || 0
    spForm.intervalMinutes = Number(cfg.intervalMinutes) || 0
    spForm.autoPush = cfg.autoPush !== false
    spForm.localPackageDir = String(cfg.localPackageDir || '')
  } catch (e: any) {
    console.warn('[UpdateSettings] 读取一致性核对配置失败:', e?.message || e)
  }
}

async function saveSelfPush(): Promise<void> {
  if (spSaving.value) return
  spSaving.value = true
  try {
    await window.api?.selfpushSaveConfig({
      enable: !!spForm.enable,
      // 数值兜底：输入框清空时 v-model.number 会给空串，落库前统一成 0
      firstDelayMinutes: Math.max(0, Number(spForm.firstDelayMinutes) || 0),
      intervalMinutes: Math.max(0, Number(spForm.intervalMinutes) || 0),
      autoPush: !!spForm.autoPush,
      localPackageDir: String(spForm.localPackageDir || ''),
    })
    await reloadSelfPush()
    $alert.success(t('Update.SelfPush.SettingsTitle'), t('Update.SelfPush.SettingsSaved'))
  } catch (e: any) {
    $alert.error(t('Update.Page.ErrorTitle'), t('Update.Page.SaveFailed', { message: e?.message || String(e) }))
  } finally {
    spSaving.value = false
  }
}

/** 向控制器索取升级服务地址（平时由主进程在建连后自动写入，这里是手动补一次） */
async function fetchServiceUrls(): Promise<void> {
  try {
    const r = await window.api?.selfpushServiceUrls()
    // 同步刷新升级配置：effectiveServerUrl 来自 updateGetConfig，
    // 只刷新一致性状态会让"实际生效地址"继续显示未配置。
    await Promise.all([reloadSelfPush(), refreshInfo()])
    if (r && r.VulnServiceUrl) {
      $alert.success(t('Update.SelfPush.SettingsTitle'), t('Update.SelfPush.ServiceUrlGot', { url: r.VulnServiceUrl }))
    } else {
      $alert.warning(t('Update.SelfPush.SettingsTitle'), t('Update.SelfPush.ServiceUrlFailed'))
    }
  } catch (e: any) {
    $alert.error(t('Update.Page.ErrorTitle'), e?.message || String(e))
  }
}

async function save(): Promise<void> {
  if (saving.value) return
  saving.value = true
  try {
    // 数值兜底：输入框清空时 v-model.number 会给出空串，落库前统一成 0
    const patch = {
      enable: !!form.enable,
      checkOnStartup: !!form.checkOnStartup,
      startupDelaySeconds: Math.max(0, Number(form.startupDelaySeconds) || 0),
      checkIntervalMinutes: Math.max(0, Number(form.checkIntervalMinutes) || 0),
      autoDownload: !!form.autoDownload,
      autoInstall: !!form.autoInstall,
      useController: !!form.useController,
      fallbackDirect: !!form.fallbackDirect,
      channel: form.channel,
      serverUrl: String(form.serverUrl || '').replace(/\/+$/, ''),
      proxyUrl: form.proxyUrl,
      ignoreCertErrors: !!form.ignoreCertErrors,
      requireSha256: !!form.requireSha256,
    }
    const cfg = await window.api?.updateSaveConfig(patch)
    applyConfig(cfg)
    info.value = { ...(info.value || {}), config: cfg }
    $alert.success(t('Update.Settings.Title'), t('Update.Page.SettingsSaved'))
  } catch (e: any) {
    $alert.error(
      t('Update.Page.ErrorTitle'),
      t('Update.Page.SaveFailed', { message: e?.message || String(e) }),
    )
  } finally {
    saving.value = false
  }
}

async function openDir(): Promise<void> {
  try {
    await window.api?.updateOpenDir()
  } catch (e: any) {
    $alert.error(t('Update.Page.ErrorTitle'), e?.message || String(e))
  }
}

onMounted(reload)
</script>

<style scoped>
/*
 * 为什么本组件要自带一份样式（2026-09-25）：
 * `.settings-*` 类在 ScanSetting.css 里是 **scoped** 引入的，只作用于 ScanSetting.vue 自己的
 * 模板元素，作用不到本子组件；本组件此前"裸奔"——.form-control 退回全局 ui-base.css 的
 * Bootstrap 规格（高约 38px），.settings-card 标题退化为浏览器默认 h6（字非常小）。
 * 这里按设置页其他页签的同一规格本地实现一遍（28px 输入框 / 13px 字 / 卡片化标题）。
 */
.update-settings {
  width: 100%;
  /* 滚动到底修复：父级滚动容器（.settings-content）没有底部留白，
     最后一行（如「安装形态」）会被裁掉一半 */
  padding-bottom: 16px;
}

/* ── 卡片（与 ScanSetting.css 同规格） ─────────────────────── */
.settings-card {
  width: 100%;
  border: 1px solid #e3e6ea;
  border-radius: 6px;
  background: #fff;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
  box-sizing: border-box;
  overflow: visible;
}
.us-card-gap { margin-bottom: 12px; }

.settings-card-header {
  margin: 0;
  padding: 6px 10px;
  font-size: 13.5px;
  font-weight: 600;
  color: #495057;
  background-color: #f8f9fa;
  border-bottom: 1px solid #e3e6ea;
  border-radius: 5px 5px 0 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.settings-card-header--flex {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  gap: 10px;
  text-overflow: clip;
}
.settings-card-header-title {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.settings-card-header-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex: 0 0 auto;
  margin-left: auto;
}

.settings-card-body { padding: 10px; }

/* ── 字段行：标签(左) + 控件(右)；勾选行 = 框 + 文字同行 ────── */
.us-field {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  margin-bottom: 10px;
}
.us-field:last-child { margin-bottom: 0; }

.us-label {
  flex-shrink: 0;
  min-width: 110px;
  max-width: 170px;
  margin: 0;
  overflow: hidden;
  font-size: 13px;
  font-weight: 500;
  color: #495057;
  white-space: nowrap;
  text-overflow: ellipsis;
}

/* 勾选行：框和文字在同一行、紧挨 */
.us-check-input {
  flex-shrink: 0;
  width: 15px;
  height: 15px;
  margin: 0;
  accent-color: #2563eb;
  cursor: pointer;
}
.us-check-input:disabled { cursor: not-allowed; }
.us-check-label {
  margin: 0;
  font-size: 13px;
  font-weight: 500;
  color: #495057;
  cursor: pointer;
  user-select: none;
}

/* ── 表单控件：覆盖全局 ui-base.css 的 Bootstrap 规格 ───────── */
.form-control,
.form-select {
  display: block;
  box-sizing: border-box;
  width: 100%;
  height: 28px;
  padding: 3px 8px;
  overflow: hidden;
  font-size: 13px;
  line-height: 1.4;
  color: #212529;
  text-overflow: ellipsis;
  white-space: nowrap;
  background-color: #fff;
  border: 1px solid #ced4da;
  border-radius: 4px;
  appearance: none;
  -webkit-appearance: none;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}
.form-control::placeholder { color: #6c757d; opacity: 1; }
.form-control:focus,
.form-select:focus {
  outline: none;
  border-color: #86b7fe;
  box-shadow: 0 0 0 3px rgba(13, 110, 253, 0.18);
}
.form-control:disabled,
.form-select:disabled {
  background-color: #e9ecef;
  color: #6c757d;
  cursor: not-allowed;
  opacity: 1;
}
.form-select {
  padding-right: 26px;
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 16 16'%3E%3Cpath fill='none' stroke='%23495057' stroke-linecap='round' stroke-linejoin='round' stroke-width='2' d='M2 5l6 6 6-6'/%3E%3C/svg%3E");
  background-repeat: no-repeat;
  background-position: right 8px center;
  background-size: 12px;
}

.us-num { max-width: 110px; flex-shrink: 1; }
.us-grow { flex: 1 1 auto; min-width: 0; }
.us-unit { flex-shrink: 0; font-size: 12px; color: #94a3b8; }

.us-hint {
  display: block;
  margin: -6px 0 8px;
  font-size: 12px;
  color: #94a3b8;
}

/* ── 只读键值行 ───────────────────────────────────────────── */
.us-kv {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  padding: 5px 9px;
  margin-bottom: 5px;
  border-radius: 5px;
  background: #f8fafc;
}
.us-k {
  flex-shrink: 0;
  font-size: 12.5px;
  color: #64748b;
}
.us-v {
  min-width: 0;
  font-size: 12.5px;
  color: #1e293b;
  text-align: right;
  word-break: break-all;
}
.us-mono { font-family: Consolas, Menlo, Monaco, monospace; font-size: 12px; }
.us-warn-text { color: #b45309; }

/* ── 保存区 ───────────────────────────────────────────────── */
.us-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 2px 4px;
}
.us-actions-inline {
  justify-content: flex-start;
  margin-top: 4px;
  margin-bottom: 0;
}
.us-dirty { font-size: 12px; color: #d97706; }
</style>
