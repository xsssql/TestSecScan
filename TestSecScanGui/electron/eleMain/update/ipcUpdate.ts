/**
 * eleMain/update/ipcUpdate.ts —— 升级模块的 IPC 通道
 *
 * 渲染层只通过这里与升级模块交互（检查/下载/应用/配置），事件则统一走 `update:event` 单向广播。
 *
 * 设计取舍：
 *   - **不放任渲染层直接调 HTTP 或写文件**：升级涉及验签、sha256 校验、进程退出，这些必须留在主进程，
 *     否则页面脚本一旦被注入就能绕过全部安全策略；
 *   - 事件走单向广播而不是 invoke 返回值：下载进度是"多次推送"，用 Promise 表达会把 UI 代码写歪。
 */

import { ipcMain, BrowserWindow, shell, app } from 'electron'
import * as path from 'path'
import * as fs from 'fs'
import {
  initUpdateModule, checkForUpdate, ensureDownloaded, applyUpdate,
  handleStartupPendingUpdate, currentConfig, currentSelf, inferSelf,
  writeUpdateConfig, skipVersion, clearSkippedVersion,
  resolveServerUrl, selfUpdateDir, readUpdateConfig, cancelDownload,
} from './updater'
import type { UpdateEvent } from './updater'
import { detectInstallForm } from './installForm'
import { PORTABLE_PACKAGE_NAME, PORTABLE_SHA_NAME } from './portable'
// 部署模式（2026-10-19）：内网部署下停用升级检查，见 components/deployMode.ts
import { readIntranetDeploy } from '../components/deployMode'
// 主进程→渲染层统一安全通道（2026-10-14）：升级检查是定时跑的后台流程，渲染帧失效时
// 裸 send 会被 Electron 内部刷满 'Error sending from webFrameMain'（外面 try/catch 拦不住）
import { sendToWindow } from '../windowSend'

/** IPC 依赖 */
export interface UpdateIpcDeps {
  /** 安装根目录 */
  root: string
  /** 取主窗口（用于广播事件） */
  getMainWindow: () => BrowserWindow | null
  /** GUI 自身版本（来自 app.getVersion()，即 package.json 的 version） */
  guiVersion: () => string
  /** 配置读写（接到 configManager 的 getYaml / setYaml） */
  config: { get: (key: string, def: any) => any; set: (key: string, value: any) => void }
  /** 日志 */
  log: (msg: string, ...args: any[]) => void
  /**
   * 解析升级服务地址的外部来源（可选）。
   * 现阶段由 main.ts 提供一个"从控制器拿到的地址"闭包；拿不到就返回空串。
   */
  resolveServerUrl?: () => string
  /**
   * 异步解析升级服务地址（2026-11-05）。
   * 配置与内存缓存都为空时，主动向控制器发一次 GetServiceUrls 再返回；
   * 拿不到返回空串（由检查流程给出「未配置」结论）。
   */
  resolveServerUrlAsync?: () => Promise<string>
  /**
   * 是否开发模式（2026-11-05）：`app.isPackaged === false`。
   * 开发态默认停用启动/定时检查与启动期待应用包处理，避免每次启动自动下载/弹升级提醒；
   * 手动「检查更新」仍可用（但不会自动下载）。
   */
  isDev?: boolean
  /** 请求应用退出（升级前调用） */
  requestQuit: () => void
}

let deps: UpdateIpcDeps | null = null

/** 广播升级事件到渲染层（窗口不在/渲染帧已失效时静默丢弃，由 windowSend 统一判定与留痕） */
function broadcast(e: UpdateEvent): void {
  sendToWindow(deps?.getMainWindow(), 'update:event', e)
}

/**
 * 供注册时机之外的模块上抛升级事件（2026-11-14）：
 * main.ts 启动阶段的安装版核对分发（runInstallerPostInstall）失败时，
 * 把「上次安装未生效 + 安装器日志原因」推给升级面板展示。
 */
export function emitUpdateEvent(e: UpdateEvent): void {
  broadcast(e)
}

/**
 * 注册升级模块 IPC。
 * @returns 初始化结果（启动阶段的待应用更新状态），供 main.ts 决定是否提示用户
 */
export function registerUpdateIpc(d: UpdateIpcDeps): void {
  deps = d

  initUpdateModule({
    root: d.root,
    config: d.config,
    emit: broadcast,
    requestQuit: d.requestQuit,
    log: d.log,
    resolveServerUrl: d.resolveServerUrl,
    resolveServerUrlAsync: d.resolveServerUrlAsync,
    isDev: () => !!d.isDev,
    self: () => {
      // 安装形态与版本每次现取：形态在升级后会变（zip → 安装版），版本在重启后才会变。
      // 这里只能走 inferSelf：currentSelf() 内部会调 d.self()（即本回调），互相递归直接爆栈
      // （2026-09-25 修复，表现为渲染层一取 update:config 就 RangeError）。
      return inferSelf('gui', d.guiVersion(), detectInstallForm(d.root).form)
    },
  })

  ipcMain.handle('update:config', () => {
    const cfg = currentConfig()
    const serverUrl = resolveServerUrl(cfg, d)
    return {
      config: cfg,
      self: currentSelf(),
      /** 实际生效的服务地址（配置为空时可能来自控制器下发） */
      effectiveServerUrl: serverUrl,
      updateDir: selfUpdateDir(d.root),
      hasPendingPackage: fs.existsSync(path.join(d.root, PORTABLE_PACKAGE_NAME)),
      hasShaFile: fs.existsSync(path.join(d.root, PORTABLE_SHA_NAME)),
      appVersion: app.getVersion(),
    }
  })

  ipcMain.handle('update:config-save', (_e, patch: Record<string, any>) => {
    // 只接受白名单键，避免渲染层往配置里塞任意字段
    const allowed = [
      'enable', 'checkOnStartup', 'checkIntervalMinutes', 'autoDownload', 'autoInstall',
      'channel', 'serverUrl', 'ignoreCertErrors', 'proxyUrl', 'requireSha256', 'startupDelaySeconds',
      'useController', 'fallbackDirect',
    ]
    const clean: Record<string, any> = {}
    for (const k of allowed) {
      if (patch && Object.prototype.hasOwnProperty.call(patch, k)) clean[k] = patch[k]
    }
    // 用户手改了服务地址 → 撤销「自动写入」标记（2026-09-25）：此后控制器下发的地址
    // 不再覆盖用户填的值（main.ts 的 onServiceUrls 以该标记为准）。
    if (clean.serverUrl !== undefined) {
      const cur = readUpdateConfig(d.config).serverUrl
      if (String(clean.serverUrl || '').replace(/\/+$/, '') !== cur) {
        writeUpdateConfig(d.config, { serverUrlAuto: false })
      }
    }
    writeUpdateConfig(d.config, clean)
    return currentConfig()
  })

  ipcMain.handle('update:check', async (_e, opts?: { manual?: boolean }) => {
    return await checkForUpdate(opts || {})
  })

  // 下载入口统一走 ensureDownloaded（2026-11-05）：
  // 后台静默下载已完成、或安装目录里已有校验通过的包时**直接返回本地路径**，
  // 用户点「立即升级」不会再重复下载几百 MB。
  ipcMain.handle('update:download', async (_e, pkg: any) => {
    return await ensureDownloaded(pkg)
  })

  /**
   * 取消正在进行的下载（2026-11-10）。
   * 只中断本次传输并保留 `.part`（下次续传）；不删已下载内容，也不触发应用阶段。
   */
  ipcMain.handle('update:cancel-download', () => {
    return cancelDownload()
  })

  ipcMain.handle('update:apply', async (_e, pkg: any, downloadedPath?: string) => {
    // 2026-11-14：面板/弹窗点「立即升级」= manual —— 安装版弹安装向导，不再静默装。
    await applyUpdate(pkg, downloadedPath, 'manual')
    return { ok: true, quitting: true }
  })

  ipcMain.handle('update:startup-check', async () => {
    return await handleStartupPendingUpdate()
  })

  /**
   * 手动应用「已躺在安装目录里的固定名 zip」。
   *
   * 与启动阶段那条路径走的是**同一个函数**（handleStartupPendingUpdate）：
   * 校验 sha256 → 流式解压到 staging → 结构校验 → 拉起独立更新器。
   * 差别只有一处：启动阶段由 main.ts 拿到结果后退出，这里由我们自己请求退出 ——
   * 否则用户点了「立即应用」却什么都不发生，比不提供这个按钮更糟。
   */
  ipcMain.handle('update:apply-pending', async () => {
    const outcome = await handleStartupPendingUpdate()
    if (outcome.status === 'staged') {
      // 稍等一拍再退：让渲染层把"正在应用，程序即将重启"画出来
      setTimeout(() => {
        try { d.requestQuit() } catch { /* 退出失败也已经被更新器接管 */ }
      }, 600)
      return { ...outcome, quitting: true }
    }
    return { ...outcome, quitting: false }
  })

  ipcMain.handle('update:skip', (_e, version: string) => {
    skipVersion(String(version || ''))
    return currentConfig()
  })

  ipcMain.handle('update:clear-skip', () => {
    clearSkippedVersion()
    return currentConfig()
  })

  /** 打开升级中间目录（排障时让用户直接把 updater.log 发过来） */
  ipcMain.handle('update:open-dir', async () => {
    const dir = selfUpdateDir(d.root)
    try {
      fs.mkdirSync(dir, { recursive: true })
    } catch { /* 已存在或不可写 */ }
    await shell.openPath(dir)
    return dir
  })

  /** 读取 updater 日志（排障用，只取尾部） */
  ipcMain.handle('update:updater-log', () => {
    const p = path.join(selfUpdateDir(d.root), 'updater.log')
    try {
      const text = fs.readFileSync(p, 'utf-8')
      return text.length > 20000 ? text.slice(text.length - 20000) : text
    } catch {
      return ''
    }
  })
}

/**
 * 启动延迟检查 + 周期检查（由 main.ts 在窗口就绪后调用一次）。
 *
 * 延迟而不是立刻检查：升级检查要走网络（拉清单 + 可能取公钥），放在启动关键路径上会拖慢开窗。
 * 默认延迟 30 秒，让用户先看到界面。
 *
 * @returns 取消函数（退出前调用，避免定时器挂着导致进程不退出）
 */
export function scheduleUpdateChecks(): () => void {
  if (!deps) return () => { /* 未初始化 */ }
  // 开发模式（2026-11-05 用户要求）：默认不做启动检查/定时检查。
  // 否则 `npm run dev` 每次启动都在后台拉清单、下载 200MB+ 并弹升级提醒，非常干扰开发。
  if (deps.isDev) {
    deps.log('[update] 开发模式：已停用启动/定时自动检查（仍可手动「检查更新」）')
    return () => { /* 开发模式：不排定时器 */ }
  }
  // 内网部署（2026-10-19）：升级服务就是用户中心域名（www.xsssql.com）。内网里既拉不到
  // 清单、又会让安全设备反复告警 —— 整块停掉定时检查，连启动延迟那一次也不排。
  // 判定读的是渲染层镜像到本端 config.yaml 的值（见 components/deployMode.ts）。
  if (readIntranetDeploy(deps.config.get)) {
    deps.log('[update] 内网部署模式：已停用升级检查（不再连接用户中心）')
    return () => { /* 内网部署：不排定时器 */ }
  }
  const cfg = readUpdateConfig(deps.config)
  if (!cfg.enable) return () => { /* 已停用 */ }

  const timers: NodeJS.Timeout[] = []
  const runCheck = (): void => {
    void checkForUpdate().catch((e) => {
      deps?.log('[update] 定时检查异常：', e?.message || e)
    })
  }
  if (cfg.checkOnStartup) {
    timers.push(setTimeout(runCheck, Math.max(0, cfg.startupDelaySeconds) * 1000))
  }
  if (cfg.checkIntervalMinutes > 0) {
    timers.push(setInterval(runCheck, cfg.checkIntervalMinutes * 60 * 1000))
  }
  return () => {
    for (const t of timers) {
      clearTimeout(t)
      clearInterval(t)
    }
  }
}

/**
 * 在创建窗口之前处理「固定名 zip 已在根目录」的场景。
 *
 * 必须在窗口创建前调用（见 updater.handleStartupPendingUpdate 注释）：
 * 一旦窗口建好、asar 与 dll 全被映射，替换就更难做；而且这里可能直接退出应用。
 *
 * @returns true 表示已交给更新器，调用方应立即 `app.quit()`
 */
export async function runStartupPendingUpdate(): Promise<boolean> {
  if (!deps) return false
  // 开发模式：安装根里遗留的固定名 zip 不要在每次启动时被自动应用（会替换开发目录）
  if (deps.isDev) {
    deps.log('[update] 开发模式：跳过启动期待应用升级包处理')
    return false
  }
  const cfg = readUpdateConfig(deps.config)
  if (!cfg.enable) return false

  const outcome = await handleStartupPendingUpdate()
  if (outcome.status === 'staged') {
    broadcast({ type: 'applying', form: 'portable', version: '' })
    return true
  }
  return false
}
