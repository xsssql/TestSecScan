/**
 * eleMain/update/updater.ts —— GUI 侧升级调度器（编排层）
 *
 * 把各专职模块串成完整流程，本身只做「决策 + 编排」，不做 IO 细节：
 *
 *   检查：读配置 → 拼清单 URL → fetchManifest（验签）→ 挑本机包体 → 比版本 → 给结论
 *   下载：流式下载到 .update/ → 校验 sha256
 *   应用：
 *     ├ 免安装版：控制器先分发节点 → 收到 apply-gui → 解压到 staging → 拉起 TestSecScanUpdater.exe
 *     └ 安装版  ：**先安装**（复制到 %TEMP% → 静默运行 → 退出），装完由新 GUI 启动时
 *                按包内 manifest 核对三端 hash 再分发（见 update/postInstall.ts）
 *
 * ★ 两种形态的顺序**故意不同**（2026-11-13 用户明确要求）：
 *   免安装版能整包替换三端，所以「控制器先把新包推给所有节点，全部就绪后才让 GUI 重启」是对的；
 *   安装版那一刻新版本还没落地，没有可供分发的包，必须先装完再核对分发。
 *
 * ## 依赖注入而非直接 require
 * 配置读写、发事件、退出应用都通过 `initUpdateModule()` 注入。这样本模块可以被单测直接加载
 * （`node --experimental-strip-types` 下 require('electron') 会失败），也避免与 configManager /
 * windowManager 互相纠缠。
 *
 * ## 安全边界（都在本层把关，不给下层绕过机会）
 *   - 清单必须验签通过（manifest.ts 负责，失败直接上抛）；
 *   - 下载必须先校验 sha256 与清单一致，否则**绝不应用**；
 *   - 「跳过此版本」只在非强制升级时生效。
 */

import fs from 'fs'
import os from 'os'
import path from 'path'
import { detectInstallForm, DEFAULT_UPDATER_NAME } from './installForm'
import type { InstallForm } from './installForm'
import { currentOS, currentArch, normalizeOS, normalizeArch } from './platform'
import { compareVersions } from './semver'
import { fetchManifest, pickLocalPackage, pickNearMissPackage, ManifestTrustError } from './manifest'
import {
  writePostInstall, writeInstallRootHint,
} from './postInstall'
import {
  getUpgradeInfo, downloadFromController, startUpgradeBatch, probeUpgradeCapability,
  onControllerUpgradeEvent, sendUpgradeGuiSelfPushDone, type ControllerUpgradeEvent,
} from './controllerTransport'
import type { Manifest, ManifestPackage } from './manifest'
import { downloadToFile, cleanupDownloadArtifacts, downloadPartPath, sha256File } from './httpClient'
import type { HttpOptions } from './httpClient'
import { DownloadCancelledError, isDownloadCancelled, throwIfCancelled } from './cancel'
import { spawn } from 'child_process'
import {
  PORTABLE_PACKAGE_NAME, PORTABLE_SHA_NAME, UPDATE_DIR,
  detectPendingPackage, stagePortablePackage, looksLikeGuiPackage,
  launchUpdater, cleanupResiduals, readPending, readApplied, readError, clearUpdateError,
  recordUpdateError, formatSha256File, writeJsonFile, readJsonFile,
  updateDir, pendingPath,
} from './portable'

// ============================================================
// 配置
// ============================================================

/** 升级模块配置（对应 GuiConfig/config.yaml 的 config.Update 段） */
export interface UpdateConfig {
  enable: boolean
  checkOnStartup: boolean
  checkIntervalMinutes: number
  autoDownload: boolean
  autoInstall: boolean
  channel: string
  /** 升级服务基址；空 = 由控制器下发的地址填充 */
  serverUrl: string
  /**
   * 「ServerUrl 是否为程序自动写入」标记（2026-09-25）。
   * 只写不读（readUpdateConfig 不读它）：控制器下发反连平台根地址时，
   * 若 ServerUrl 为空或本标记为 true 则自动落盘；用户在设置页手改过（保存时标记被置 false）则永不覆盖。
   */
  serverUrlAuto?: boolean
  ignoreCertErrors: boolean
  proxyUrl: string
  /** 固定名 zip 无 sha256 时是否拒绝（默认 true） */
  requireSha256: boolean
  /** 用户「跳过此版本」 */
  skippedVersion: string
  lastCheckAt: string
  lastResult: string
  /** 启动检查的延迟秒数（避免拖慢启动） */
  startupDelaySeconds: number
  /**
   * 是否通过控制器中转升级（2026-11-05，默认 true）。
   * 控制器在内网可经 wasm.ProxyUrl 出网；GUI 只通过 TCP 向控制器要清单/分片。
   */
  useController: boolean
  /**
   * 控制器不支持新指令/未连接时是否回退 GUI 直连升级服务（仅兼容期，默认 true）。
   */
  fallbackDirect: boolean
}

/** 配置默认值（与 GuiConfig/config.yaml 的注释保持一致） */
export const DEFAULT_UPDATE_CONFIG: UpdateConfig = {
  enable: true,
  checkOnStartup: true,
  checkIntervalMinutes: 720,
  // 2026-11-05 用户要求：启用自动升级后应**先静默下载，下载完成再提示**，
  // 避免用户点「立即升级」后干等几百 MB。新装默认开启自动下载；自动安装仍默认关闭。
  autoDownload: true,
  autoInstall: false,
  channel: 'stable',
  serverUrl: '',
  ignoreCertErrors: true,
  proxyUrl: '',
  requireSha256: true,
  skippedVersion: '',
  lastCheckAt: '',
  lastResult: '',
  startupDelaySeconds: 30,
  useController: true,
  fallbackDirect: true,
}

/** 配置读写的注入点（由 main.ts 接到 configManager 的 getYaml/setYaml） */
export interface ConfigAccessor {
  get: (key: string, defaultValue: any) => any
  set: (key: string, value: any) => void
}

const CONFIG_PREFIX = 'config.Update'

/** 读取升级配置（缺键自动回落默认值） */
export function readUpdateConfig(accessor: ConfigAccessor): UpdateConfig {
  const g = <K extends keyof UpdateConfig>(key: K, def: UpdateConfig[K]): UpdateConfig[K] => {
    try {
      const v = accessor.get(`${CONFIG_PREFIX}.${capitalize(key)}`, def)
      return (v === undefined || v === null ? def : v) as UpdateConfig[K]
    } catch {
      return def
    }
  }
  return {
    enable: !!g('enable', DEFAULT_UPDATE_CONFIG.enable),
    checkOnStartup: !!g('checkOnStartup', DEFAULT_UPDATE_CONFIG.checkOnStartup),
    checkIntervalMinutes: Number(g('checkIntervalMinutes', DEFAULT_UPDATE_CONFIG.checkIntervalMinutes)) || 0,
    autoDownload: !!g('autoDownload', DEFAULT_UPDATE_CONFIG.autoDownload),
    autoInstall: !!g('autoInstall', DEFAULT_UPDATE_CONFIG.autoInstall),
    channel: String(g('channel', DEFAULT_UPDATE_CONFIG.channel) || 'stable'),
    serverUrl: String(g('serverUrl', DEFAULT_UPDATE_CONFIG.serverUrl) || '').replace(/\/+$/, ''),
    ignoreCertErrors: !!g('ignoreCertErrors', DEFAULT_UPDATE_CONFIG.ignoreCertErrors),
    proxyUrl: String(g('proxyUrl', DEFAULT_UPDATE_CONFIG.proxyUrl) || ''),
    requireSha256: g('requireSha256', DEFAULT_UPDATE_CONFIG.requireSha256) !== false,
    skippedVersion: String(g('skippedVersion', DEFAULT_UPDATE_CONFIG.skippedVersion) || ''),
    lastCheckAt: String(g('lastCheckAt', DEFAULT_UPDATE_CONFIG.lastCheckAt) || ''),
    lastResult: String(g('lastResult', DEFAULT_UPDATE_CONFIG.lastResult) || ''),
    startupDelaySeconds: Number(g('startupDelaySeconds', DEFAULT_UPDATE_CONFIG.startupDelaySeconds)) || 0,
    useController: g('useController', DEFAULT_UPDATE_CONFIG.useController) !== false,
    fallbackDirect: g('fallbackDirect', DEFAULT_UPDATE_CONFIG.fallbackDirect) !== false,
  }
}

/** 写入升级配置的若干字段 */
export function writeUpdateConfig(accessor: ConfigAccessor, patch: Partial<UpdateConfig>): void {
  for (const [k, v] of Object.entries(patch)) {
    if (v === undefined) continue
    accessor.set(`${CONFIG_PREFIX}.${capitalize(k)}`, v)
  }
}

function capitalize(s: string): string {
  return s.charAt(0).toUpperCase() + s.slice(1)
}

// ============================================================
// 自描述信息
// ============================================================

/** 本机身份（用于从清单里挑包体） */
export interface SelfInfo {
  component: string
  version: string
  os: string
  arch: string
  form: InstallForm
}

/** 检查结果 */
export interface CheckResult {
  status: 'no-update' | 'update-available' | 'skipped' | 'error' | 'not-configured' | 'disabled'
  message?: string
  self?: SelfInfo
  remote?: ManifestPackage | null
  manifest?: Manifest
  /** 是否完成了签名公钥的首次固化（便于 UI 提示） */
  firstTrust?: boolean
  /**
   * 首次固化时的公钥指纹。
   * 必须带出去：TOFU 的**唯一一次**人工核对机会就是"第一次拉清单"，界面看不到指纹就只能盲信。
   */
  keyHash?: string
  /** 升级包是否已在后台下载完成（2026-11-05：界面据此提示"点立即升级即可安装"） */
  downloaded?: boolean
}

/** 事件类型（主进程通过 IPC 广播给渲染层） */
export type UpdateEvent =
  | { type: 'check-start' }
  /**
   * manual=true 表示用户主动点的「检查更新」（界面已自行展示结果，弹窗不该再抢一次）。
   * autoDownloading=true 表示后台正在静默下载升级包：此时**不要**弹提醒，
   * 下载完成后会再发 `download-ready`（2026-11-05 用户要求：先下完再提示）。
   */
  | { type: 'check-result'; result: CheckResult; manual?: boolean; autoDownloading?: boolean }
  | { type: 'download-progress'; received: number; total: number; fileName: string }
  | { type: 'download-done'; fileName: string; path: string; sha256: string }
  /**
   * 下载被用户取消（2026-11-10）：不是失败，界面应停止画进度而**不弹错误框**。
   * 已下载的 `.part` 保留，下次点「立即升级」会按 Range 续传。
   */
  | { type: 'download-cancelled'; fileName?: string }
  /**
   * 自动下载完成（静默下载结束）。渲染层据此弹「发现新版本」提醒 —— 此时点「立即升级」
   * 不会再等下载，直接进入解压/应用阶段。
   */
  | { type: 'download-ready'; result: CheckResult; download: { path: string; sha256: string; size: number }; manual?: boolean }
  | { type: 'stage-progress'; written: number; total: number; current: string }
  | { type: 'applying'; form: InstallForm; version: string }
  | { type: 'error'; stage: string; message: string }
  | { type: 'startup-cleanup'; removed: string[] }

/** 依赖注入 */
export interface UpdateDeps {
  /** 安装根目录 */
  root: string
  /** 本机自述（component/os/arch/form/version） */
  self: () => SelfInfo
  /** 配置读写 */
  config: ConfigAccessor
  /** 事件广播（渲染层 UI） */
  emit: (e: UpdateEvent) => void
  /** 请求主进程退出（应用升级前调用） */
  requestQuit: () => void
  /** 日志 */
  log?: (msg: string, ...args: any[]) => void
  /** 覆盖 ServerUrl（例如由控制器下发）；返回空串表示没有 */
  resolveServerUrl?: () => string
  /**
   * 异步解析 ServerUrl（2026-11-05）：配置为空且内存缓存也没有时，主动向控制器
   * 发一次 GetServiceUrls 再返回。此前只在启动时预热一次，TCP 未连上就永远拿不到，
   * 于是后台检查一直报「未配置升级服务地址」。
   */
  resolveServerUrlAsync?: () => Promise<string>
  /**
   * 是否开发模式（2026-11-05 用户要求）：开发态**默认停用自动更新** ——
   * 不做启动/定时检查、不自动下载；用户手动点「检查更新」仍可正常查，
   * 但不会在后台替他下载几百 MB（避免每次启动都弹升级提醒）。
   */
  isDev?: () => boolean
}

let deps: UpdateDeps | null = null

/** 初始化升级模块（main.ts 在 app ready 前调用一次） */
export function initUpdateModule(d: UpdateDeps): void {
  deps = d
  initBatchEventBridge()
}

function need(): UpdateDeps {
  if (!deps) throw new Error('升级模块尚未初始化（请先调用 initUpdateModule）')
  return deps
}

function log(msg: string, ...args: any[]): void {
  if (deps?.log) deps.log(msg, ...args)
  else console.log('[update]', msg, ...args)
}

// ============================================================
// 服务地址
// ============================================================

/** 解析升级服务基址：用户配置优先，其次由外部（控制器）下发 */
export function resolveServerUrl(cfg: UpdateConfig, d: { resolveServerUrl?: () => string }): string {
  if (cfg.serverUrl) return cfg.serverUrl
  try {
    return String(d.resolveServerUrl?.() || '').replace(/\/+$/, '')
  } catch {
    return ''
  }
}

/** 组装 HTTP 选项（忽略证书 / 代理） */
function httpOptions(cfg: UpdateConfig): HttpOptions {
  return { ignoreCertErrors: cfg.ignoreCertErrors, proxyUrl: cfg.proxyUrl || undefined, timeoutMs: 30000 }
}

// ============================================================
// 检查更新
// ============================================================

/** 记录检查结果（时间 + 结论） */
function recordCheck(d: UpdateDeps, status: CheckResult['status'], message?: string): void {
  writeUpdateConfig(d.config, {
    lastCheckAt: new Date().toISOString(),
    lastResult: message ? `${status}:${message}` : status,
  })
}

/**
 * 统一处理“发现新版本”：自动下载开启时先静默下载、下完再提醒（2026-11-05）。
 * 直连与控制器两条检查路径共用，避免行为漂移。
 */
function emitUpdateAvailable(result: CheckResult, cfg: UpdateConfig, opts: { manual?: boolean }): CheckResult {
  const d = need()
  recordCheck(d, 'update-available')
  if (cfg.autoDownload) {
    d.emit({ type: 'check-result', result, manual: !!opts.manual, autoDownloading: true })
    void startBackgroundDownload(result, { manual: !!opts.manual, autoInstall: cfg.autoInstall })
    return result
  }
  d.emit({ type: 'check-result', result, manual: !!opts.manual })
  return result
}

/** 控制器能力缓存：旧控制器不识别新指令时 2.5s 超时，直接回退直连（不必等完整请求超时）。 */
let controllerCapability: { supported: boolean; at: number } | null = null

async function requireControllerUpgradeCapability(): Promise<void> {
  if (controllerCapability?.supported) return
  if (controllerCapability && !controllerCapability.supported && Date.now() - controllerCapability.at < 5 * 60_000) {
    throw new Error('控制器不支持中介式升级（旧版本）')
  }
  const cap = await probeUpgradeCapability(2500)
  controllerCapability = { supported: !!cap, at: Date.now() }
  if (!cap) throw new Error('控制器不支持中介式升级（旧版本）')
}

/** 控制器中介式检查：向控制器要清单结论（控制器负责出网/验签/缓存）。 */
async function checkViaController(
  cfg: UpdateConfig,
  self: SelfInfo,
  opts: { manual?: boolean },
): Promise<CheckResult> {
  const d = need()
  d.emit({ type: 'check-start' })
  await requireControllerUpgradeCapability()
  const info = await getUpgradeInfo(self, cfg.channel, cfg.autoDownload)
  if (!info.Success) {
    const message = info.Error || '控制器升级检查失败'
    recordCheck(d, 'error', message)
    d.emit({ type: 'error', stage: 'check', message })
    return { status: 'error', message, self }
  }
  const item = info.GUI
  if (!item) {
    const message = '控制器没有返回 GUI 组件的升级信息'
    recordCheck(d, 'error', message)
    d.emit({ type: 'error', stage: 'check', message })
    return { status: 'error', message, self }
  }
  const pkg = item.Package
    ? ({ ...item.Package, viaController: true } as unknown as ManifestPackage)
    : null
  if (!pkg) {
    // LatestVersion 严格跟随四元组匹配（匹配不到保持为空）；近失配走独立诊断字段。
    // 实测报障：云端把 setup.exe 标成 portable，安装版匹配不到却显示"已是最新版本"。
    const nearVersion = item.NearMissVersion || ''
    const nearForm = item.NearMissForm || ''
    if (nearVersion && compareVersions(nearVersion, self.version) === 1) {
      const formHint = nearForm ? `（云端形态 ${nearForm}）` : ''
      const message =
        `云端已发布 ${nearVersion}${formHint}，但没有匹配本机（${self.os}/${self.arch}/${self.form}）的包体。` +
        '请到升级服务后台核对该包的"形态"：setup.exe 应为 installer，zip 应为 portable，改后需删除重传（编辑接口不支持改形态）并重新发布'
      recordCheck(d, 'error', message)
      d.emit({ type: 'error', stage: 'check', message })
      return { status: 'error', message, self }
    }
    recordCheck(d, 'no-update')
    return { status: 'no-update', self }
  }
  const cmp = compareVersions(pkg.version, self.version)
  if (cmp === null) {
    const message = `版本号无法比较：控制器清单 ${pkg.version} / 本机 ${self.version}`
    recordCheck(d, 'error', message)
    d.emit({ type: 'error', stage: 'check', message })
    return { status: 'error', message, self }
  }
  if (cmp <= 0) {
    recordCheck(d, 'no-update')
    return { status: 'no-update', self }
  }
  if (!pkg.mandatory && cfg.skippedVersion === pkg.version) {
    recordCheck(d, 'skipped', pkg.version)
    return { status: 'skipped', self, remote: pkg, message: pkg.version }
  }
  const result: CheckResult = { status: 'update-available', self, remote: pkg }
  return emitUpdateAvailable(result, cfg, opts)
}

/**
 * 检查是否有可用更新。
 *
 * 不会抛异常（错误以 `status:'error'` 返回），因为调用点包括"启动后静默检查"这类
 * 不该打扰用户的场景，由调用方决定提示方式。
 */
export async function checkForUpdate(opts: { manual?: boolean } = {}): Promise<CheckResult> {
  const d = need()
  const cfg = readUpdateConfig(d.config)
  const self = d.self()

  if (!cfg.enable) return { status: 'disabled', self }

  // 开发模式（2026-11-05 用户要求）：默认停用自动更新。
  //   - 非手动检查（启动/定时/渲染层后台触发）直接返回 disabled，不联网；
  //   - 手动检查仍可查，但强制关闭自动下载/自动安装，避免开发机每次启动下几百 MB。
  const dev = !!d.isDev?.()
  if (dev && !opts.manual) {
    return { status: 'disabled', self, message: '开发模式默认停用自动更新检查（可手动检查）' }
  }
  if (dev) {
    cfg.autoDownload = false
    cfg.autoInstall = false
  }

  // 控制器中介式检查（2026-11-05）：GUI 在内网，由控制器拉清单/验签并缓存包。
  // 控制器未连接/旧版本不支持时按配置回退直连（兼容期）。
  if (cfg.useController && !dev) {
    try {
      return await checkViaController(cfg, self, opts)
    } catch (e: any) {
      if (!cfg.fallbackDirect) {
        const message = e?.message || String(e)
        recordCheck(d, 'error', message)
        d.emit({ type: 'error', stage: 'check', message })
        return { status: 'error', message, self }
      }
      log('控制器升级检查失败，回退直连升级服务：', e?.message || e)
    }
  }

  // 服务地址：用户配置优先；为空时先读缓存，仍为空就**主动向控制器索取一次**
  // （2026-11-05：以前的预热只在启动时跑一次，TCP 未连上就永远拿不到，用户只会看到
  // 「未配置升级服务地址」。现在检查时自愈，不依赖启动时序。）
  let serverUrl = resolveServerUrl(cfg, d)
  if (!serverUrl && d.resolveServerUrlAsync) {
    try {
      serverUrl = String(await d.resolveServerUrlAsync() || '').replace(/\/+$/, '')
    } catch (e: any) {
      log('向控制器索取升级服务地址失败：', e?.message || e)
    }
  }
  if (!serverUrl) {
    return {
      status: 'not-configured',
      self,
      message: '未配置升级服务地址（请在「设置 → 软件升级」填写，或确认控制器可下发 WasmServiceUrl）',
    }
  }

  d.emit({ type: 'check-start' })

  // record 提到 try 之外：catch 分支也要用它记录失败结果
  const record = (status: CheckResult['status'], message?: string): void => {
    writeUpdateConfig(d.config, {
      lastCheckAt: new Date().toISOString(),
      lastResult: message ? `${status}:${message}` : status,
    })
  }

  try {
    // 直连路径只按 channel 拉全量清单（与控制器 FetchUpgradeManifest 同口径），
    // component/os/arch/form 的匹配全部交给客户端 pickLocalPackage（严格四元组）做——
    // 2026-11-14 实测：带上 form 过滤会把「同平台其它形态」的包体从清单里滤掉，
    // pickNearMissPackage 的近失配诊断就永远看不到（表现为消息里缺"云端形态 X"）。
    const res = await fetchManifest({
      root: d.root,
      serverUrl,
      channel: cfg.channel,
      ...httpOptions(cfg),
    })

    const remote = pickLocalPackage(res.manifest, self)
    const done = (status: CheckResult['status'], message?: string): CheckResult => {
      record(status, message)
      return {
        status, self, remote, manifest: res.manifest, firstTrust: res.firstTrust,
        keyHash: res.meta?.keyHash,
        message,
      }
    }

    if (!remote) {
      // 清单里没有匹配本机（组件/系统/架构/形态任一不符）的包体。
      // 这**不是**"已是最新"，而是"服务端没有为本机发布包"，要能区分开便于排障。
      // 近失配（同组件+系统+架构、其它形态）优先 —— 实测报障：云端把 setup.exe 标成
      // portable，安装版匹配不到却显示"已是最新版本"。
      const near = pickNearMissPackage(res.manifest, self)
      const latest = near?.version || res.manifest.components?.[self.component]?.latest || ''
      if (latest && compareVersions(latest, self.version) === 1) {
        const formHint = near?.form ? `（云端形态 ${near.form}）` : ''
        return done('error',
          `服务端已发布 ${self.component} ${latest}${formHint}，但没有匹配本机（${self.os}/${self.arch}/${self.form}）的包体。` +
          '请到升级服务后台核对该包的"形态"：setup.exe 应为 installer，zip 应为 portable，改后需删除重传（编辑接口不支持改形态）并重新发布')
      }
      return done('no-update')
    }

    const cmp = compareVersions(remote.version, self.version)
    if (cmp === null) {
      return done('error', `版本号无法比较：清单 ${remote.version} / 本机 ${self.version}`)
    }
    if (cmp <= 0) return done('no-update')

    // 「跳过此版本」只在非强制升级时生效
    if (!remote.mandatory && cfg.skippedVersion === remote.version) {
      return done('skipped', remote.version)
    }

    const result: CheckResult = {
      status: 'update-available', self, remote, manifest: res.manifest, firstTrust: res.firstTrust,
      keyHash: res.meta?.keyHash,
    }
    return emitUpdateAvailable(result, cfg, opts)
  } catch (err: any) {
    const message = err instanceof ManifestTrustError
      ? `${err.message}（安全校验未通过，已拒绝升级）`
      : (err?.message || String(err))
    log('检查更新失败：', message)
    record('error', message)
    d.emit({ type: 'error', stage: 'check', message })
    return { status: 'error', message, self }
  }
}

// ============================================================
// 下载
// ============================================================

/** 下载结果 */
export interface DownloadOutcome {
  path: string
  sha256: string
  size: number
}

/** 最近一次成功下载的包（用于「后台已下载 → 用户点立即升级」时跳过一次重下） */
interface DownloadedPackage extends DownloadOutcome {
  version: string
  fileName: string
  form: string
}
let lastDownloaded: DownloadedPackage | null = null

/** 当前后台下载任务（同一包只允许一个，避免手动检查与定时检查并发重复下载） */
let backgroundDownload: {
  key: string
  promise: Promise<void>
  /** 该任务是否只由手动检查触发（false=后台检查也参与过 → 下载完应弹提醒） */
  state: { manual: boolean }
} | null = null

function packageKey(pkg: ManifestPackage): string {
  return `${pkg.form}|${pkg.version}|${pkg.sha256}|${pkg.fileName || ''}`
}

/** 本地包体路径（与 downloadPackage 的落盘位置保持同一契约） */
function packageDestPath(pkg: ManifestPackage): string {
  const d = need()
  return pkg.form === 'portable'
    ? path.join(d.root, PORTABLE_PACKAGE_NAME)
    : path.join(updateDir(d.root), pkg.fileName || `update-${pkg.version}`)
}

/**
 * 确保升级包已下载且校验通过。
 *
 * 复用优先级：
 *   ① 本进程刚下载过（lastDownloaded）；
 *   ② 安装根/升级目录里已存在同名包且 sha256 与清单一致（上次下载、离线放置、或后台静默下载已完成）；
 *   ③ 真正走网络下载。
 *
 * 「复用」不只是省流量：自动下载开启时，后台已经把包下完，用户点「立即升级」必须
 * **立刻**进入解压/应用，而不是再下几百 MB（2026-11-05 用户报障的体验问题）。
 */
export async function ensureDownloaded(pkg: ManifestPackage): Promise<DownloadOutcome> {
  const cached = lastDownloaded
  if (cached && cached.version === pkg.version && cached.sha256 === pkg.sha256 &&
      cached.form === pkg.form && fs.existsSync(cached.path)) {
    return { path: cached.path, sha256: cached.sha256, size: cached.size }
  }
  const hit = await reuseDownloadedFile(pkg)
  if (hit) return hit
  return downloadPackage(pkg)
}

/** 清掉免安装版的 sha256 伴随文件（换包时必须一起删，否则旧 hash 会误导离线校验） */
function removePortableShaSidecar(pkg: ManifestPackage): void {
  if (pkg.form !== 'portable') return
  try { fs.rmSync(path.join(need().root, PORTABLE_SHA_NAME), { force: true }) } catch { /* ignore */ }
}

/**
 * 检查「安装根/升级目录里已有的同名包」是否就是清单要求的那个（sha256 + 大小）。
 *
 * 2026-11-05：hash/大小不一致时**连 `.part` 一起删掉**再下载。
 * 典型场景：1.4.5 在云端被替换成同版本号的新包 —— 旧正式文件/旧 part 都不是新内容，
 * 留着只会让续传拼出必错的包（最终还是要重下，白等一轮）。
 */
/** 删除某目标下**不属于当前 sha** 的 .part（保留可续传的那一份） */
function removeOtherParts(dest: string, keep: string): void {
  const dir = path.dirname(dest)
  const base = path.basename(dest)
  let names: string[] = []
  try { names = fs.readdirSync(dir) } catch { return }
  for (const n of names) {
    if (n === path.basename(keep)) continue
    if (n === base + '.part' || (n.startsWith(base + '.') && n.endsWith('.part'))) {
      try { fs.rmSync(path.join(dir, n), { force: true }) } catch { /* ignore */ }
    }
  }
}

async function reuseDownloadedFile(pkg: ManifestPackage): Promise<DownloadOutcome | null> {
  const dest = packageDestPath(pkg)
  try {
    const st = fs.statSync(dest)
    if (st.isFile()) {
      if (!pkg.size || st.size === pkg.size) {
        const sha = await sha256File(dest)
        if (sha === pkg.sha256) {
          lastDownloaded = {
            path: dest, sha256: sha, size: st.size,
            version: pkg.version, fileName: pkg.fileName, form: pkg.form,
          }
          log(`复用已下载的升级包：${dest}（sha256=${sha}）`)
          return { path: dest, sha256: sha, size: st.size }
        }
      }
      log(`已存在的升级包与云端 sha256/大小不一致（可能是同版本号换包），删除后重新下载：${dest}`)
      // 只删正式文件与「不属于当前 sha」的 part；当前 sha 的 part 保留用于续传。
      try { fs.rmSync(dest, { force: true }) } catch { /* ignore */ }
      removeOtherParts(dest, downloadPartPath(dest, pkg.sha256))
      removePortableShaSidecar(pkg)
    }
  } catch { /* 不存在或不可读 → 正常走下载 */ }
  return null
}

/**
 * 下载串行化（2026-11-05）：portable 包的落盘路径是**固定名**
 * `<安装根>/TestSecScan-update.zip`，两个下载并发会互相覆盖（写 .part + rename）。
 * 用户点「立即升级」与后台静默下载完全可能同时发生；这里用一把 Promise 链锁，
 * 后到者排队，拿到锁后先**再查一次**本地包（前一个可能已经下完）。
 */
let downloadLock: Promise<void> = Promise.resolve()

function withDownloadLock<T>(fn: () => Promise<T>): Promise<T> {
  const prev = downloadLock
  let release!: () => void
  downloadLock = new Promise<void>((r) => { release = r })
  return prev.catch(() => { /* 前一个失败也要放行 */ }).then(fn).finally(release)
}

// ============================================================
// 取消下载（2026-11-10）
// ============================================================

/**
 * 下载代次：每次用户取消 +1。
 *
 * 为什么需要它：下载是**串行排队**的（downloadLock）。用户取消时正在跑的那一个会被 abort，
 * 但排在后面的任务（例如后台静默下载 + 用户点「立即升级」恰好同时发生）拿到锁后会
 * "顺手再下一遍" —— 对用户来说就是点了取消却还在下载。排队任务在拿到锁后比对代次，
 * 不一致就直接按取消结束。取消之后重新点「立即升级」会捕获新代次，正常开始（并可续传）。
 */
let downloadCancelEpoch = 0

/** 当前真正在跑的下载（downloadLock 保证同一时刻最多一个） */
let activeDownload: { key: string; fileName: string; controller: AbortController } | null = null

/**
 * 取消正在进行的升级包下载。
 *
 * 语义：**只停止本次下载，不删已下载的 `.part`** —— 下次点「立即升级」按 Range 续传，
 * 不白等已下载的几百 MB。返回 cancelled=false 表示当前没有在跑的下载（可能只是排队中，
 * 代次已递增，排队任务同样会以取消结束）。
 */
export function cancelDownload(): { cancelled: boolean; fileName?: string } {
  downloadCancelEpoch++
  const active = activeDownload
  if (!active) {
    log('用户取消下载（当前没有进行中的下载任务）')
    return { cancelled: false }
  }
  try { active.controller.abort() } catch { /* ignore */ }
  log(`用户取消下载：${active.fileName || active.key}`)
  return { cancelled: true, fileName: active.fileName }
}


/**
 * 后台静默下载（自动下载开启时由 checkForUpdate 触发，**不阻塞检查结果返回**）。
 *
 * 完成后发 `download-ready`：渲染层据此才弹「发现新版本」提醒。
 * 失败时补发一次 `autoDownloading:false` 的 check-result，让提醒照常出现
 * （用户可以手动重试，不会被"静默失败"吞掉）。
 */
function startBackgroundDownload(
  result: CheckResult,
  opts: { manual: boolean; autoInstall: boolean },
): void {
  const d = need()
  const pkg = result.remote
  if (!pkg) return
  const key = packageKey(pkg)
  if (backgroundDownload) {
    if (backgroundDownload.key === key) {
      // 同一包已在下载：只要这一次是后台检查，下载完成后就该弹提醒（不能被首次手动检查的
      // manual=true 永久压住，否则用户开着面板手动检查后再也不会有提醒）
      if (!opts.manual) backgroundDownload.state.manual = false
      log('该版本已在后台下载中，跳过重复任务')
    } else {
      // 已有**另一个版本**在下载：不排队（可能还要几分钟），直接让本次提醒照常出现，
      // 用户点「立即升级」时由 downloadPackage 的锁排队并复用结果。
      log('已有其它版本正在后台下载，本次直接提示用户')
      d.emit({ type: 'check-result', result, manual: opts.manual, autoDownloading: false })
    }
    return
  }

  const state = { manual: opts.manual }
  const task = (async () => {
    let dl: DownloadOutcome
    try {
      dl = await ensureDownloaded(pkg)
    } catch (e: any) {
      // 用户取消：不弹错误、不发"自动下载失败"，也不伪造 download-ready
      if (isDownloadCancelled(e)) {
        log('后台自动下载已被用户取消')
        return
      }
      const message = e?.message || String(e)
      log('后台自动下载失败：', message)
      d.emit({ type: 'error', stage: 'download', message: `自动下载升级包失败：${message}` })
      // 失败也必须让用户知道有新版本（否则开启自动下载后永远等不到提示）
      d.emit({ type: 'check-result', result, manual: state.manual, autoDownloading: false })
      return
    }

    // 自动安装时不再弹提醒（马上就会退出重启，弹窗只会闪一下）
    if (!opts.autoInstall) {
      d.emit({
        type: 'download-ready',
        result: { ...result, downloaded: true },
        download: dl,
        manual: state.manual,
      })
      return
    }

    log(`自动安装已开启，开始应用 ${pkg.version}`)
    try {
      await applyUpdate(pkg, dl.path, 'auto')
    } catch (e: any) {
      const message = e?.message || String(e)
      log('自动安装失败：', message)
      d.emit({ type: 'error', stage: 'apply', message: `自动安装失败：${message}` })
      // 下载已完成，仍发 download-ready，让用户可手动点「立即升级」重试
      d.emit({
        type: 'download-ready',
        result: { ...result, downloaded: true },
        download: dl,
        manual: state.manual,
      })
    }
  })().finally(() => {
    if (backgroundDownload?.key === key) backgroundDownload = null
  })

  backgroundDownload = { key, promise: task, state }
}

/** 通过控制器分片下载升级包（GUI 在内网，控制器负责出网/缓存）。 */
async function downloadPackageViaController(
  pkg: ManifestPackage,
  dest: string,
  cfg: UpdateConfig,
  signal?: AbortSignal,
): Promise<DownloadOutcome> {
  const d = need()
  log(`开始从控制器下载 ${pkg.fileName}（${pkg.size} 字节）sha256=${pkg.sha256}`)
  const res = await downloadFromController(pkg as any, dest, {
    log: (m, ...a) => log(m, ...a),
    signal,
    onProgress: (received, total) => d.emit({
      type: 'download-progress', received, total, fileName: pkg.fileName,
    }),
  })
  if (!res.sha256 || res.sha256.toLowerCase() !== String(pkg.sha256).toLowerCase()) {
    try { fs.rmSync(dest, { force: true }) } catch { /* ignore */ }
    throw new Error(`升级包校验失败：清单 sha256=${pkg.sha256}，实际 ${res.sha256 || '(未能计算)'}`)
  }
  if (pkg.form === 'portable') {
    try {
      fs.writeFileSync(path.join(d.root, PORTABLE_SHA_NAME), formatSha256File(res.sha256, PORTABLE_PACKAGE_NAME), 'utf-8')
    } catch (e: any) {
      log('写 sha256 伴随文件失败（不影响升级）：', e?.message || e)
    }
  }
  lastDownloaded = {
    path: dest, sha256: res.sha256, size: res.size,
    version: pkg.version, fileName: pkg.fileName, form: pkg.form,
  }
  d.emit({ type: 'download-done', fileName: pkg.fileName, path: dest, sha256: res.sha256 })
  log(`控制器下载完成 ${pkg.fileName} sha256=${res.sha256}`)
  return { path: dest, sha256: res.sha256, size: res.size }
}

/**
 * 下载本机对应的升级包到 `.update/` 目录，并校验 sha256。
 *
 * 校验失败会删除已下载文件并抛错 —— **绝不允许把一个 sha256 不符的包交给应用阶段**。
 */
export async function downloadPackage(pkg: ManifestPackage): Promise<DownloadOutcome> {
  const epoch = downloadCancelEpoch
  return withDownloadLock(async () => {
    // 排队期间用户点了取消 → 本次也不再下（否则"取消"看起来没效果）
    if (epoch !== downloadCancelEpoch) {
      need().emit({ type: 'download-cancelled', fileName: pkg.fileName })
      throw new DownloadCancelledError()
    }
    // 排队期间前一个下载可能已经完成了同一个包 → 直接复用，不再下第二遍
    const hit = await reuseDownloadedFile(pkg)
    if (hit) return hit

    const controller = new AbortController()
    // 校验期间也可能刚好被取消（大包算 hash 要几秒）
    if (epoch !== downloadCancelEpoch) controller.abort()
    activeDownload = { key: packageKey(pkg), fileName: pkg.fileName, controller }
    try {
      return await downloadPackageInner(pkg, controller.signal)
    } catch (e) {
      if (isDownloadCancelled(e) || controller.signal.aborted) {
        // 统一成同一种错误再上抛（调用方据此静默收尾）
        need().emit({ type: 'download-cancelled', fileName: pkg.fileName })
        throw new DownloadCancelledError()
      }
      throw e
    } finally {
      if (activeDownload?.controller === controller) activeDownload = null
    }
  })
}

async function downloadPackageInner(pkg: ManifestPackage, signal: AbortSignal): Promise<DownloadOutcome> {
  const d = need()
  const cfg = readUpdateConfig(d.config)
  const destDir = updateDir(d.root)
  fs.mkdirSync(destDir, { recursive: true })

  // 免安装版使用固定文件名，便于"离线丢文件"与人工核对
  const dest = packageDestPath(pkg)

  // 控制器中介式下载（2026-11-05）：GUI 不直连升级服务，按 offset 向控制器要分片。
  if (pkg.viaController) {
    return downloadPackageViaController(pkg, dest, cfg, signal)
  }

  const downloadOnce = (resume: boolean) => {
    log(`${resume ? '开始/继续' : '从头'}下载 ${pkg.fileName}（${pkg.size} 字节）→ ${dest}`)
    return downloadToFile(pkg.url, dest, {
      ...httpOptions(cfg),
      expectedSize: pkg.size,
      resume,
      // 2026-11-05：part 按云端 sha256 隔离，并带上期望 hash 做崩溃恢复/最终校验
      resumeKey: pkg.sha256,
      expectedSha256: pkg.sha256,
      signal,
      onProgress: (received, total) => d.emit({
        type: 'download-progress', received, total, fileName: pkg.fileName,
      }),
    })
  }

  let res = await downloadOnce(true)
  let actual = res.sha256 || ''
  if (!actual && fs.existsSync(dest)) {
    try { actual = await sha256File(dest) } catch { actual = '' }
  }

  if (actual !== pkg.sha256) {
    // 续传拼出来的包 hash 不对（典型：旧版本 part 混入 / 本地 part 损坏）。
    // 删掉正式文件与所有 part，**从零重下一次**；仍然不对就是服务端清单与包体不一致，报错。
    const resumed = res.resumedFrom > 0
    log(`升级包校验失败（resumed=${resumed}）：清单 ${pkg.sha256}，实际 ${actual || '(未能计算)'}`)
    cleanupDownloadArtifacts(dest)
    removePortableShaSidecar(pkg)

    if (resumed) {
      // 取消发生在"删旧 part → 重下"之间时不要再发起一次下载
      throwIfCancelled(signal)
      log('已删除续传数据，从头重新下载一次')
      res = await downloadOnce(false)
      actual = res.sha256 || ''
      if (!actual && fs.existsSync(dest)) {
        try { actual = await sha256File(dest) } catch { actual = '' }
      }
    }

    if (actual !== pkg.sha256) {
      cleanupDownloadArtifacts(dest)
      const msg = `升级包校验失败：清单 sha256=${pkg.sha256}，实际 ${actual || '(未能计算)'}。已删除下载文件。`
      d.emit({ type: 'error', stage: 'download', message: msg })
      throw new Error(msg)
    }
  }

  // 免安装版额外写一份 sha256 伴随文件：让"手动放置 zip"的离线路径也能被校验
  if (pkg.form === 'portable') {
    try {
      fs.writeFileSync(path.join(d.root, PORTABLE_SHA_NAME), formatSha256File(actual, PORTABLE_PACKAGE_NAME), 'utf-8')
    } catch (e: any) {
      log('写 sha256 伴随文件失败（不影响升级）：', e?.message || e)
    }
  }

  lastDownloaded = {
    path: dest, sha256: actual, size: res.size,
    version: pkg.version, fileName: pkg.fileName, form: pkg.form,
  }
  d.emit({ type: 'download-done', fileName: pkg.fileName, path: dest, sha256: actual })
  log(`下载完成 ${pkg.fileName} sha256=${actual}`)
  return { path: dest, sha256: actual, size: res.size }
}

// ============================================================
// 应用
// ============================================================

// ============================================================
// 控制器批次（等待节点全部就绪后才允许 GUI 重启）
// ============================================================

const GUI_BATCH_FILE = 'gui-batch.json'

function guiBatchMarkerPath(): string {
  const d = need()
  return path.join(d.root, 'GuiConfig', 'update', GUI_BATCH_FILE)
}

interface PendingGuiBatch {
  id: string
  mode: string
  version: string
  resolve: () => void
  reject: (e: Error) => void
  promise: Promise<void>
  timer: NodeJS.Timeout
}

let pendingGuiBatch: PendingGuiBatch | null = null
/** 控制器可能比 GUI 先发 apply（回包与 apply 同 tick），先缓存 batchID 避免丢失 */
let pendingApplyBatchID = ''
/**
 * 控制器可能比 GUI 先发"批次失败"（StartUpgradeBatch 回包与 run() 失败同 tick），
 * 先缓存失败信息；waitControllerBatchReady 建好等待者后立即消费（2026-11-10）。
 */
let pendingBatchFailure: { id: string; message: string } | null = null
let batchBridgeReady = false

/**
 * 把批次失败快照整理成可直接展示的文案（含失败节点）。
 *
 * 控制器只给状态机数据，**展示口径必须在 GUI 侧统一**：弹窗与面板用的是同一个字段，
 * 各写一份格式化迟早出现"弹窗说 3 个节点失败、面板说 2 个"。
 */
function formatBatchFailure(payload: any): string {
  const snap = payload?.Batch
  const targets: any[] = Array.isArray(snap?.Targets) ? snap.Targets : []
  const failed = targets.filter((t) => String(t?.State || '') === 'failed')
  const head = String(payload?.Error || snap?.Error || '控制器升级批次失败')
  if (failed.length === 0) return head
  const lines = failed.map((t) => {
    const name = String(t?.Name || t?.UUID || t?.Component || '未知目标')
    const comp = String(t?.Component || '')
    const detail = String(t?.Error || '')
    return `- ${name}${comp ? `（${comp}）` : ''}${detail ? `：${detail}` : ''}`
  })
  return `${head}\n失败节点：\n${lines.join('\n')}`
}

function initBatchEventBridge(): void {
  // 控制器事件处理器**每次 init 都重新注册**：controllerTransport 在测试/重连场景会被
  // reset（upgradeEventHandler 置空），只在首次注册会导致批次失败事件丢失。
  // 它是单槽 handler（后注册覆盖前一个），不存在叠加调用。
  try {
    onControllerUpgradeEvent((e: ControllerUpgradeEvent) => {
      if (e.type === 'apply-gui') {
        const id = String((e.payload as any)?.BatchID || '')
        const b = pendingGuiBatch
        if (!b || (id && id !== b.id)) {
          pendingApplyBatchID = id
          return
        }
        clearTimeout(b.timer)
        pendingGuiBatch = null
        b.resolve()
        return
      }
      if (e.type === 'batch-failed') {
        // 2026-11-10：批次失败立即唤醒等待者，不再干等 15 分钟超时。
        // 失败节点在 payload.Batch.Targets 里（State=failed），由 formatBatchFailure 汇总。
        const id = String((e.payload as any)?.BatchID || '')
        const message = formatBatchFailure(e.payload)
        const b = pendingGuiBatch
        if (!b || (id && id !== b.id)) {
          if (id) pendingBatchFailure = { id, message }
          return
        }
        clearTimeout(b.timer)
        pendingGuiBatch = null
        b.reject(new Error(message))
        return
      }
      if (e.type === 'controller-restart') {
        // 控制器马上会被终止，由守护（单机 GUI supervisor / 系统服务）拉起；
        // 新进程启动期 TrySelfSwap 应用 .new。这里只留日志，不做抢占式重启。
        log('控制器准备重启（升级流程最后一步）')
      }
    })
  } catch (e: any) {
    log('注册控制器升级事件失败：', e?.message || e)
  }

  if (batchBridgeReady) return
  batchBridgeReady = true
  // 安装版不再在这里挂钩子：装完的核对分发由 update/postInstall.ts 独立驱动
  // （2026-11-13 —— 旧实现是「GUI 重启 → 先 selfpush → 完成后通知控制器」，
  //   但那时机器上还可能是旧版本；现在整条链路搬到 postInstall，单一所有者便于定位问题）。
}

function writeGuiBatchMarker(batchID: string, mode: string, version: string): void {
  const d = need()
  try {
    writeJsonFile(guiBatchMarkerPath(), {
      BatchID: batchID, Mode: mode, Version: version, At: new Date().toISOString(),
    })
  } catch { /* 标记失败不阻断升级 */ }
}

function readGuiBatchMarker(): { BatchID: string; Mode: string; Version: string } | null {
  const d = need()
  return readJsonFile<any>(guiBatchMarkerPath())
}

function clearGuiBatchMarker(): void {
  const d = need()
  try { fs.rmSync(guiBatchMarkerPath(), { force: true }) } catch { /* ignore */ }
}

/**
 * 启动控制器批次并等待「UpgradeApplyGui」。
 *
 * 控制器保证：所有在线节点推送完成并重启校验通过后才发 apply；控制器自己最后重启。
 * GUI 在这里等待，避免“GUI 先重启、节点还没升级”的版本错配。
 */
async function waitControllerBatchReady(pkg: ManifestPackage, cfg: UpdateConfig): Promise<string> {
  const d = need()
  const r = await startUpgradeBatch(d.self(), cfg.channel)
  if (!r.Success || !r.Batch) {
    // 旧批次已失败时把快照一起带出去（用户点重试最常撞到的就是它）
    if (r.Batch && r.Batch.State === 'failed') {
      throw new Error(formatBatchFailure({ Error: r.Error || r.Batch.Error, Batch: r.Batch }))
    }
    throw new Error(r.Error || '控制器拒绝启动升级批次')
  }
  const batchID = r.Batch.ID
  if (r.Batch.State === 'done') return batchID
  // 回包即失败（旧控制器/极快失败）：直接抛，不必建等待者
  if (r.Batch.State === 'failed') {
    throw new Error(formatBatchFailure({ BatchID: batchID, Error: r.Batch.Error, Batch: r.Batch }))
  }
  // 失败事件可能比回包先到（同 tick）：回包后立即消费缓存
  if (pendingBatchFailure) {
    if (pendingBatchFailure.id === batchID) {
      const msg = pendingBatchFailure.message
      pendingBatchFailure = null
      throw new Error(msg)
    }
    // 其它批次的旧缓存不应影响本次
    pendingBatchFailure = null
  }

  let resolveFn!: () => void
  let rejectFn!: (e: Error) => void
  const promise = new Promise<void>((resolve, reject) => { resolveFn = resolve; rejectFn = reject })
  const timer = setTimeout(() => {
    if (pendingGuiBatch?.id === batchID) {
      pendingGuiBatch = null
      rejectFn(new Error('等待控制器分发/重启节点超时（15 分钟）'))
    }
  }, 15 * 60 * 1000)
  pendingGuiBatch = {
    id: batchID, mode: r.Batch.Mode, version: pkg.version,
    resolve: resolveFn, reject: rejectFn, promise, timer,
  }
  if (pendingApplyBatchID && pendingApplyBatchID === batchID) {
    pendingApplyBatchID = ''
    clearTimeout(timer)
    pendingGuiBatch = null
    resolveFn()
    return batchID
  }
  log(`已启动控制器升级批次 ${batchID}（模式 ${r.Batch.Mode}），等待节点分发完成…`)
  await promise
  return batchID
}

/**
 * 升级触发来源：
 *   manual —— 用户在升级面板/弹窗点了「立即升级」（IPC update:apply）→ 安装版**弹出安装向导**；
 *   auto   —— 设置里开了「自动安装」时后台检查发现新版本自动走 → 安装版保持**静默安装**。
 * （2026-11-14：手动路径必须能看到安装过程，静默失败的排查成本太高，且用户明确期望看到安装界面。）
 */
export type ApplySource = 'manual' | 'auto'

/**
 * 应用已下载的升级包。
 *
 * **两种形态顺序不同（2026-11-13 修正）**：
 *
 *   安装版：先安装 → 退出 → 新 GUI 启动时核对三端 hash 并按需分发
 *           （见 update/postInstall.ts）。绝不能在安装前让控制器"下发到各节点"——
 *           那时新版本还没落到机器上，没有任何新包可发（用户报障的就是这个）。
 *
 *   免安装版：仍走控制器批次（所有在线节点推送完成、重启校验通过后才允许本机重启），
 *           因为整包替换能覆盖三端，先分发再重启不会出现版本的中间态。
 *
 * 返回后调用方通常应立即退出应用。
 */
export async function applyUpdate(pkg: ManifestPackage, downloadedPath?: string, source: ApplySource = 'manual'): Promise<void> {
  const d = need()
  const cfg = readUpdateConfig(d.config)

  // 容错（2026-11-05）：调用方可能只给了包信息（例如后台已下载完成、重启后重试），
  // 此时按「本地已有校验通过的包 → 复用，否则补下载」处理，避免直接报"未找到升级包"。
  let pkgPath = String(downloadedPath || '')
  if (!pkgPath || !fs.existsSync(pkgPath)) {
    pkgPath = (await ensureDownloaded(pkg)).path
  }

  if (pkg.form === 'installer') {
    // ★ 先安装：不启动控制器批次、不等待 apply-gui。
    //   装完之后新版本 GUI 会按包内 manifest 核对三端，不一致再由 GUI 分发。
    d.emit({ type: 'applying', form: pkg.form as InstallForm, version: pkg.version })
    await applyInstaller(pkg, pkgPath, source)
    d.requestQuit()
    return
  }

  // 免安装版：控制器先把包推给所有在线节点并重启校验，收到 apply-gui 才允许本机重启。
  // **applying 必须在批次成功之后发**：批次失败时 GUI 一步都不能应用（有护栏用例钉着）。
  if (cfg.useController && pkg.viaController) {
    const batchID = await waitControllerBatchReady(pkg, cfg)
    writeGuiBatchMarker(batchID, pkg.form, pkg.version)
  }

  d.emit({ type: 'applying', form: pkg.form as InstallForm, version: pkg.version })
  await applyPortable(pkg, cfg)
  d.requestQuit()
}

/** 免安装版应用：解压到 staging 后拉起更新器 */
async function applyPortable(pkg: ManifestPackage, cfg: UpdateConfig): Promise<void> {
  const d = need()
  const zipPath = path.join(d.root, PORTABLE_PACKAGE_NAME)
  if (!fs.existsSync(zipPath)) {
    throw new Error(`未找到待应用的升级包：${zipPath}`)
  }

  // 复用 GUI 下载时写的 sha256 伴随文件（若存在）做二次校验；手动放置场景也走同一逻辑
  const pkgInfo = detectPendingPackage(d.root) || {
    zipPath, zipSize: fs.statSync(zipPath).size, expectedSha256: pkg.sha256,
  }
  if (!pkgInfo.expectedSha256 && cfg.requireSha256) {
    throw new Error(
      `升级包缺少 sha256 校验值（${PORTABLE_SHA_NAME}）。` +
      '如确认来源可信，可在「升级设置」中关闭"需要校验值"。',
    )
  }

  const staged = await stagePortablePackage(d.root, pkgInfo, {
    version: pkg.version,
    form: 'portable',
    skipSha256Check: !cfg.requireSha256,
    onProgress: (written, total, current) => d.emit({ type: 'stage-progress', written, total, current }),
  })
  log(`已解压到 staging（${staged.files} 个文件 / ${staged.bytes} 字节），准备拉起更新器`)

  const form = detectInstallForm(d.root)
  const restartExe = process.execPath
  // 同机部署时，Go 三端在替换前需要停下（GUI 自身不管理三端进程，这里只声明要停的名字）
  const stopProcesses = ['TestSecController.exe', 'TestSecScanClient.exe', 'TestSecScanAiAgent.exe']
  const startProcesses: string[] = []

  try {
    const pid = launchUpdater({
      root: d.root,
      updaterName: form.updater || DEFAULT_UPDATER_NAME,
      waitPid: process.pid,
      restartExe,
      stopProcesses,
      startProcesses,
    })
    log(`更新器已启动（PID ${pid}），本进程随后退出，由更新器完成替换并重启`)
  } catch (err: any) {
    recordUpdateError(d.root, 'launch-updater', err)
    d.emit({ type: 'error', stage: 'launch-updater', message: err?.message || String(err) })
    throw err
  }
  void staged
}

/**
 * 安装版应用：把安装包复制到 %TEMP% 后按来源启动——
 *   manual（用户点「立即升级」）→ 弹出安装向导（可见、可取消，路径预填原路径）；
 *   auto（自动安装）→ 静默运行（/S --updated --force-run，装完自动拉起新 GUI）。
 *
 * 为什么必须复制出去（2026-11-13）：
 *   electron-builder 的卸载器在 `${isUpdated}` 时会把 `$INSTDIR` 里的**每一项**改名到
 *   `$PLUGINSDIR\old-install` 再 `RMDir /r $INSTDIR`。安装包原本下载在 `<root>/.update/`，
 *   当 root 恰好是安装根时，正在运行的 setup.exe 就在被清空的范围里 ——
 *   轻则卸载器 `Abort`（安装器报 `uninstallFailed: 2`），重则安装包自我删除。
 *   放到 %TEMP% 就不可能被这次安装动到。
 *
 * 安装路径沿用：GUI 把「当前 exe 所在目录」写进 %TEMP% 的提示文件，NSIS 侧
 * `TssApplyInstallRootHint` 读取后覆盖 `$INSTDIR`（注册表 InstallLocation 是第一来源，
 * 提示文件是注册表缺失时的兜底）。见 build/installer.nsh。
 *
 * 装完的核对分发**不在这里**：本进程即将退出，由新版本 GUI 启动时读标记执行
 * （update/postInstall.ts），核对基准是安装包里自带的 components/manifest.json。
 */
async function applyInstaller(pkg: ManifestPackage, setupPath: string, source: ApplySource = 'manual'): Promise<void> {
  const d = need()
  if (!fs.existsSync(setupPath)) {
    throw new Error(`未找到安装包：${setupPath}`)
  }

  // ① 复制到 %TEMP%（先校验再复制，避免"复制成功但内容不对"）
  if (pkg.sha256) {
    const actual = await sha256File(setupPath)
    if (String(actual).toLowerCase() !== String(pkg.sha256).toLowerCase()) {
      throw new Error(`安装包校验失败（sha256 与清单不一致）：${actual}`)
    }
  }
  const tmpSetup = path.join(os.tmpdir(), `TestSecScan-${pkg.version || 'update'}-setup.exe`)
  try {
    fs.copyFileSync(setupPath, tmpSetup)
  } catch (e: any) {
    recordUpdateError(d.root, 'copy-installer', e)
    throw new Error(`复制安装包到临时目录失败：${e?.message || e}`)
  }
  log(`安装包已复制到临时目录：${tmpSetup}`)

  // ② 告诉安装器「装回原路径」（原路径 = 当前 exe 所在目录）
  const hint = writeInstallRootHint(path.dirname(process.execPath))
  if (hint) log(`已写安装路径提示：${hint}`)

  // ③ 写「装完要核对」标记（安装后 root 可能整体换过，两处都写，见 postInstall.ts）。
  //    SetupPath（2026-11-14）：记录 %TEMP% 副本路径，静默安装失败时 postInstall
  //    第 2 次重试会改用**安装向导**重跑这份副本（自愈），所以必须留得下它的位置。
  writePostInstall(d.root, {
    Version: pkg.version, Form: 'installer', At: new Date().toISOString(), Attempts: 0,
    SetupPath: tmpSetup,
  })
  log(`已写安装完成标记（版本 ${pkg.version}），安装后由新版本 GUI 核对三端 hash`)

  // ④ 启动安装器，按触发来源分两种形态（2026-11-14）：
  //    manual（用户点「立即升级」）→ 弹出安装向导：
  //      - 经 `cmd /c start` 走 ShellExecute 语义：本 GUI 未提权时也能正确触发 UAC
  //        （直接 CreateProcess 一个 requireAdministrator 的 exe 会报 740）；
  //      - 不带 /S，NSIS 向导可见（路径已按注册表/提示文件预填原安装路径），完成后自动拉起新 GUI。
  //    auto（设置了自动安装的后台升级）→ 保持静默：
  //      - /S 静默 + --updated（跳过"程序正在运行"提示与目录页）+ --force-run
  //        （electron-builder 模板在 assisted+静默下只有 isForceRun 才会在装完拉起 GUI；
  //         旧版 GUI 发起的升级不带 --force-run，由 installer.nsh 的 customInstall 兜底拉起）。
  //    两种形态都经 cmd /c start 再断一层父子链：双保险防止 NSIS 清场 taskkill 把安装器自己带走。
  //
  // ★ 必须用 windowsVerbatimArguments 手工拼命令行（2026-11-14 联调实测踩坑）：
  //   Node 对参数数组里的内嵌引号按 MSVCRT 规则转义成 \"，而 cmd.exe 不认 ——
  //   `spawn('cmd.exe', ['/s','/c', 'start "" "C:\\a b\\setup.exe"'])` 实际收到的是
  //   `start \"\" \"C:\\a b\\setup.exe\"`，start 直接找不到文件静默退出（E2E 实锤）。
  const silent = source === 'auto'
  const args = silent ? ['/S', '--updated', '--force-run'] : ['--updated']
  // verbatim + 单元素数组：Node 原样拼接整条命令行（不再做任何转义）
  const rawCmdLine = `/s /c start "" "${tmpSetup}" ${args.join(' ')}`
  try {
    const child = spawn('cmd.exe', [rawCmdLine], {
      detached: true, stdio: 'ignore', windowsHide: true, windowsVerbatimArguments: true,
    })
    child.unref()
    log(silent
      ? `安装包已静默启动（cmd PID ${child.pid}）：cmd ${rawCmdLine}`
      : `安装向导已启动（cmd PID ${child.pid}）：cmd ${rawCmdLine}`)
  } catch (err: any) {
    recordUpdateError(d.root, 'launch-installer', err)
    d.emit({ type: 'error', stage: 'launch-installer', message: err?.message || String(err) })
    throw err
  }
}

// ============================================================
// 启动时的待应用更新处理
// ============================================================

/** 启动检查结果 */
export interface StartupUpdateOutcome {
  status: 'none' | 'staged' | 'error' | 'cleanup'
  message?: string
}

/**
 * 启动阶段处理「固定名 zip 已经在安装根目录」的情况。
 *
 * **必须在创建窗口之前调用**：一旦窗口建好、asar 与 dll 全被映射，替换就更难做了；
 * 而且这里可能直接退出应用（交由更新器替换），越早越干净。
 *
 * 同时承担两件收尾工作：
 *   - 检测到 `applied.json` 且版本已生效 → 清理 staging / `.trash`（及历史 `.old`）/ 包体；
 *   - 检测到 `error.json` → 把失败原因带出去（由 UI 展示），并清掉记录避免反复提示。
 */
export async function handleStartupPendingUpdate(): Promise<StartupUpdateOutcome> {
  const d = need()

  // 2026-11-10：每次启动都清一遍升级残留（旧版 `.old*`、上次失败/崩溃留下的 `.trash.*`、
  // 过期 staging）。不依赖 applied.json —— 否则"升级失败一次"就会把临时文件永久留在机器上。
  const startupResiduals = cleanupResiduals(d.root, { removeApplied: false })
  if (startupResiduals.length > 0) {
    log(`启动清理升级残留：${startupResiduals.join(', ')}`)
  }

  // ① 收尾：上次升级已完成 → 清理残留
  // 注意 cleaned 单独跟踪：applied.json 存在但版本没变时（替换未生效）我们**什么都没做**，
  // 此时状态必须是 none 而不是 cleanup，否则调用方会误以为已经清理干净。
  let cleaned = false
  const applied = readApplied(d.root)
  if (applied) {
    const current = d.self().version
    if (!applied.version || applied.version === current) {
      const removed = cleanupResiduals(d.root, {
        removeApplied: true,
        // 2026-11-10：升级不再保留 .old 备份；trash 是替换时删不掉的临时文件，
        // movedOld 仅用于清理历史版本留下的旧备份。
        trash: applied.trash,
        movedOld: applied.movedOld,
      })
      log(`上次升级（${applied.version || '未知版本'}）已完成，已清理残留：${removed.join(', ') || '无'}`)
      d.emit({ type: 'startup-cleanup', removed })
      cleaned = true
    } else {
      // 版本没变：可能是替换没生效（例如权限不足），保留现场便于排查
      log(`记录显示已升级到 ${applied.version}，但当前版本仍为 ${current}，保留现场待排查`)
    }
  }

  // ② 上次失败 → 带出原因
  const errMark = readError(d.root)
  if (errMark) {
    clearUpdateError(d.root)
    const msg = `上次升级失败（阶段：${errMark.stage}）：${errMark.message}`
    d.emit({ type: 'error', stage: errMark.stage, message: msg })
    return { status: 'error', message: msg }
  }

  // ③ 待应用包体
  const pending = detectPendingPackage(d.root)
  if (!pending) return { status: cleaned ? 'cleanup' : 'none' }

  const cfg = readUpdateConfig(d.config)
  try {
    const staged = await stagePortablePackage(d.root, pending, {
      version: readPending(d.root)?.version || '',
      form: 'portable',
      skipSha256Check: !cfg.requireSha256,
      onProgress: (written, total, current) => d.emit({ type: 'stage-progress', written, total, current }),
    })
    if (!looksLikeGuiPackage(staged.stagedDir)) {
      throw new Error('升级包内容校验未通过')
    }
    const form = detectInstallForm(d.root)
    launchUpdater({
      root: d.root,
      updaterName: form.updater || DEFAULT_UPDATER_NAME,
      waitPid: process.pid,
      restartExe: process.execPath,
      stopProcesses: ['TestSecController.exe', 'TestSecScanClient.exe', 'TestSecScanAiAgent.exe'],
    })
    log(`检测到待应用升级包（${staged.files} 个文件），已启动更新器并准备退出`)
    return { status: 'staged', message: `正在升级到 ${readPending(d.root)?.version || '新版本'}，程序即将重启` }
  } catch (err: any) {
    const message = err?.message || String(err)
    log('启动阶段处理待应用升级包失败：', message)
    recordUpdateError(d.root, 'startup-pending', err)
    d.emit({ type: 'error', stage: 'startup-pending', message })
    return { status: 'error', message }
  }
}

// ============================================================
// 便捷：跳过此版本 / 重置跳过
// ============================================================

/** 记录「跳过此版本」 */
export function skipVersion(version: string): void {
  writeUpdateConfig(need().config, { skippedVersion: version })
}

/** 清除「跳过此版本」记录 */
export function clearSkippedVersion(): void {
  writeUpdateConfig(need().config, { skippedVersion: '' })
}

/**
 * GUI 重启后收尾：如果本次重启是升级批次的一部分，通知控制器“GUI 已完成”。
 *
 * 控制器据此才进入最后一步（重启控制器自身）。TCP 未就绪时重试，最多 2 分钟。
 *
 * ★ 2026-11-13：安装版**不再走这里** —— 它的核对分发由 update/postInstall.ts 驱动，
 *   完成后自己通知控制器（没有批次，BatchID 为空）。这里只剩免安装版批次。
 */
export function resumeGuiUpgradeBatchAfterRestart(delayMs = 3000): void {
  const marker = readGuiBatchMarker()
  if (!marker || !marker.BatchID) return
  const startAt = Date.now()
  const trySend = (): void => {
    // 可能已被 selfpush 完成钩子提前发送并清标记
    if (!readGuiBatchMarker()) return
    const ok = sendUpgradeGuiSelfPushDone({
      BatchID: marker.BatchID,
      Version: marker.Version || '',
    })
    if (ok) {
      log(`已通知控制器：GUI 升级完成（批次 ${marker.BatchID}）`)
      clearGuiBatchMarker()
      return
    }
    if (Date.now()-startAt > 2 * 60 * 1000) {
      log('通知控制器 GUI 升级完成失败（TCP 长时间未就绪），保留标记待下次启动')
      return
    }
    setTimeout(trySend, 2000)
  }
  setTimeout(trySend, delayMs)
}

/** 当前配置快照（供设置页展示） */
export function currentConfig(): UpdateConfig {
  return readUpdateConfig(need().config)
}

/** 当前本机自述（含判定出的安装形态与判定依据） */
export function currentSelf(): SelfInfo & { formSource: string; updaterReady: boolean } {
  const d = need()
  const info = detectInstallForm(d.root)
  const self = d.self()
  return {
    ...self,
    form: info.form,
    formSource: info.source,
    updaterReady: fs.existsSync(path.join(d.root, info.updater || DEFAULT_UPDATER_NAME)),
  }
}

/** 把「本机身份」从运行环境推导出来（main.ts 用；OS/架构映射集中在这里） */
export function inferSelf(component: string, version: string, form: InstallForm): SelfInfo {
  const os = currentOS()
  const arch = currentArch()
  if (!os) throw new Error(`无法识别的操作系统：${process.platform}（需补平台映射表）`)
  if (!arch) throw new Error(`无法识别的架构：${process.arch}（需补平台映射表）`)
  return { component, version, os, arch, form }
}

/** 供设置页/诊断用：把任意平台字符串归一化 */
export { normalizeOS, normalizeArch }

/** 升级中间目录（供渲染层展示路径） */
export function selfUpdateDir(root: string): string {
  return updateDir(root)
}

/** 待应用标记路径（测试与诊断用） */
export function selfPendingPath(root: string): string {
  return pendingPath(root)
}

/** 写一个最小的 pending.json（仅测试/排障用；正常流程由 stagePortablePackage 负责） */
export function writePendingDebug(root: string, version: string): void {
  fs.mkdirSync(updateDir(root), { recursive: true })
  writeJsonFile(pendingPath(root), { version, form: 'portable', sha256: '', stagedAt: new Date().toISOString() })
}

/** 导出便于单测引用 */
export { UPDATE_DIR, PORTABLE_PACKAGE_NAME, PORTABLE_SHA_NAME }
