/**
 * eleMain/update/portable.ts —— 免安装版升级：固定名 zip 的检测、校验与暂存
 *
 * ## 契约（写进打包脚本与文档，双方共同遵守）
 * 免安装版的升级包是安装根目录下**固定文件名**的 zip：
 *
 *     <InstallRoot>/TestSecScan-update.zip
 *     <InstallRoot>/TestSecScan-update.sha256.txt   （可选，内容 `<sha256>  <文件名>`）
 *
 * 为什么用固定名：这样「离线升级」成为一等公民 —— 内网隔离环境下，用户用 U 盘把 zip
 * 拷到根目录、启动 GUI 即完成升级，不需要任何网络。也正因如此，「启动时检测」不是冗余。
 *
 * ## 为什么 GUI 只做"解压到 staging"，不做替换
 * GUI 运行时，`TestSecScanGui.exe`、`resources/app.asar`、Chromium 的 dll/pak 全被 Windows 锁定，
 * **运行中的 exe 可以改名但不能被覆盖或删除**，而 `app.asar` 被 mmap 后连改名都可能失败
 * （详见 md/自动升级方案.md 6.5.2）。所以替换必须交给一个不占用这些文件的第三方进程 ——
 * 随包分发的 `TestSecScanUpdater.exe`。
 *
 * ## 关键技巧：从 staging 复制更新器到临时目录再启动
 * 若直接运行 `<root>/TestSecScanUpdater.exe`，更新器自身占用了根目录文件，替换根目录时就要处理
 * "更新器替换自己"。复制到 `%TEMP%` 再启动既避开这个循环，又顺带实现了**更新器自升级**
 * （staging 里带的是新版本更新器）。
 */

// ⚠️ 必须用 safeFs（original-fs）：暂存目录含 resources/app.asar，
// Electron 的 fs 会把该路径当 ASAR 包解析（写/删都会报 "Invalid package"）
import fs from './safeFs'
import os from 'os'
import path from 'path'
import { spawn } from 'child_process'
import { extractZipFileToDir } from './zipStream'
import { sha256File } from './httpClient'

/** 免安装版升级包的固定文件名（契约，勿改；打包脚本与文档同步依赖它） */
export const PORTABLE_PACKAGE_NAME = 'TestSecScan-update.zip'
/** 伴随的 sha256 校验文件（可选） */
export const PORTABLE_SHA_NAME = 'TestSecScan-update.sha256.txt'
/** 下载/升级过程产生的中间目录（位于安装根之下） */
export const UPDATE_DIR = '.update'
/** 解压暂存目录 */
export const STAGING_DIR = 'staging'
export const PENDING_FILE = 'pending.json'
export const APPLIED_FILE = 'applied.json'
export const ERROR_FILE = 'error.json'

/** 暂存完成、等待更新器执行的标记 */
export interface PendingUpdate {
  version: string
  form: string
  sha256: string
  stagedAt: string
  /** 包体文件名（便于日志排查） */
  fileName?: string
  /** 更新器可执行文件名 */
  updater?: string
}

/** 上次应用结果 */
export interface AppliedUpdate {
  version: string
  appliedAt: string
  files: number
  bytes: number
  /**
   * 替换时因"旧文件删不掉"而临时改名的路径（2026-11-10 起不再有 .old 备份）。
   * 正常升级后更新器会立即删；删不掉的由本次启动清理。
   */
  trash?: string[]
  /** 旧版字段（1.4.x 曾把旧文件保留为 .old），仅用于读取历史 applied.json 并清理 */
  movedOld?: string[]
}

/** 升级失败记录（下次启动时展示原因） */
export interface UpdateError {
  at: string
  stage: string
  message: string
}

/** 免安装版包体检测结果 */
export interface PendingPackage {
  zipPath: string
  zipSize: number
  /** 期望的 sha256（来自 .sha256.txt；无则 null） */
  expectedSha256: string | null
}

// ============================================================
// 路径
// ============================================================

export function updateDir(root: string): string {
  return path.join(root, UPDATE_DIR)
}
export function stagingDir(root: string): string {
  return path.join(updateDir(root), STAGING_DIR)
}
export function pendingPath(root: string): string {
  return path.join(updateDir(root), PENDING_FILE)
}
export function appliedPath(root: string): string {
  return path.join(updateDir(root), APPLIED_FILE)
}
export function errorPath(root: string): string {
  return path.join(updateDir(root), ERROR_FILE)
}

// ============================================================
// 检测与校验
// ============================================================

/** 检测安装根目录下是否存在待应用的免安装版包，不存在返回 null */
export function detectPendingPackage(root: string): PendingPackage | null {
  const zipPath = path.join(root, PORTABLE_PACKAGE_NAME)
  let stat: fs.Stats
  try {
    stat = fs.statSync(zipPath)
  } catch {
    return null
  }
  if (!stat.isFile() || stat.size <= 0) return null

  let expectedSha256: string | null = null
  try {
    expectedSha256 = parseSha256File(fs.readFileSync(path.join(root, PORTABLE_SHA_NAME), 'utf-8'))
  } catch { /* 无伴随文件属正常（手动放置场景） */ }

  return { zipPath, zipSize: stat.size, expectedSha256 }
}

/**
 * 解析 sha256 文件内容，兼容 `sha256sum` 的两种格式：
 *   `<64hex>  <filename>`  /  纯 `<64hex>`
 */
export function parseSha256File(content: string): string | null {
  const text = String(content ?? '').trim()
  if (!text) return null
  const m = text.match(/\b([0-9a-fA-F]{64})\b/)
  return m ? m[1].toLowerCase() : null
}

/** 生成 sha256 伴随文件内容（sha256sum 兼容格式） */
export function formatSha256File(sha256: string, fileName: string): string {
  return `${sha256}  ${fileName}\n`
}

/** 安全读取 JSON 文件；不存在或损坏返回 null */
export function readJsonFile<T>(p: string): T | null {
  try {
    const raw = fs.readFileSync(p, 'utf-8')
    const parsed = JSON.parse(raw)
    return parsed && typeof parsed === 'object' ? (parsed as T) : null
  } catch {
    return null
  }
}

/** 原子写 JSON（先写 .tmp 再 rename，避免半截文件被下次启动读到） */
export function writeJsonFile(p: string, value: unknown): void {
  fs.mkdirSync(path.dirname(p), { recursive: true })
  const tmp = p + '.tmp'
  fs.writeFileSync(tmp, JSON.stringify(value, null, 2), 'utf-8')
  fs.renameSync(tmp, p)
}

export function readPending(root: string): PendingUpdate | null {
  return readJsonFile<PendingUpdate>(pendingPath(root))
}
export function readApplied(root: string): AppliedUpdate | null {
  return readJsonFile<AppliedUpdate>(appliedPath(root))
}
export function readError(root: string): UpdateError | null {
  return readJsonFile<UpdateError>(errorPath(root))
}

// ============================================================
// 结构与合法性校验
// ============================================================

/** Electron 包体一定有的标志性文件（用于判断"这确实是一个 GUI 升级包"） */
const PACKAGE_MARKERS = [
  path.join('resources', 'app.asar'),
  'TestSecScanGui.exe',
  'TestSecScanGui',
  'TestSecScan.exe',
]

/**
 * 校验解压后的暂存目录确实是一个 GUI 安装包。
 *
 * 为什么必须校验：固定名 zip 允许用户手工放置，若放错文件（例如把某个业务数据包改名丢进来），
 * 更新器会按"整目录覆盖"执行，可能把程序目录搞坏。校验成本极低但能挡住这类事故。
 */
export function looksLikeGuiPackage(dir: string): boolean {
  for (const marker of PACKAGE_MARKERS) {
    try {
      if (fs.statSync(path.join(dir, marker)).isFile() || fs.existsSync(path.join(dir, marker))) return true
    } catch { /* 继续试下一个标记 */ }
  }
  return false
}

// ============================================================
// 暂存（解压 + 校验 + 写 pending.json）
// ============================================================

export interface StageOptions {
  version: string
  form?: string
  /** 跳过 sha256 校验（仅当调用方已明确要求忽略，且已在 UI 上二次确认过风险） */
  skipSha256Check?: boolean
  /** 解压进度回调 */
  onProgress?: (written: number, total: number, current: string) => void
}

export interface StageResult {
  stagedDir: string
  files: number
  bytes: number
  sha256: string
  pending: PendingUpdate
}

/**
 * 校验并解压免安装版包体到 `.update/staging`，成功后写 `pending.json`。
 *
 * **不做替换** —— 替换由 `TestSecScanUpdater.exe` 在 GUI 退出后完成。
 * 失败时清理 staging 但**保留 zip**（便于用户重试或人工检查），并写 `error.json`。
 */
export async function stagePortablePackage(
  root: string,
  pkg: PendingPackage,
  opts: StageOptions,
): Promise<StageResult> {
  const staging = stagingDir(root)
  // 每次重新暂存都清空，避免上一轮的残留文件混进来
  fs.rmSync(staging, { recursive: true, force: true })
  fs.mkdirSync(staging, { recursive: true })

  const stage = (err: unknown, name: string) => {
    const message = err instanceof Error ? err.message : String(err)
    writeJsonFile(errorPath(root), { at: new Date().toISOString(), stage: name, message } satisfies UpdateError)
    return message
  }

  // ① 校验 zip 自身 sha256（流式，不整包进内存）
  let actualSha = ''
  try {
    actualSha = await sha256File(pkg.zipPath)
  } catch (err) {
    throw new Error(stage(err, 'hash'))
  }
  if (pkg.expectedSha256 && actualSha !== pkg.expectedSha256) {
    const msg = `升级包校验失败：期望 sha256=${pkg.expectedSha256}，实际 ${actualSha}。已取消升级。`
    stage(new Error(msg), 'hash')
    throw new Error(msg)
  }
  if (!pkg.expectedSha256 && !opts.skipSha256Check) {
    const msg = `升级包缺少 sha256 校验文件（${PORTABLE_SHA_NAME}），已按安全策略取消升级。` +
      '如确认来源可信，可在升级设置中允许"无校验值继续"。'
    stage(new Error(msg), 'hash')
    throw new Error(msg)
  }

  // ② 流式解压到 staging
  let extracted
  try {
    extracted = await extractZipFileToDir(pkg.zipPath, staging, { onProgress: opts.onProgress })
  } catch (err) {
    throw new Error(stage(err, 'extract'))
  }

  // ③ 结构校验
  if (!looksLikeGuiPackage(staging)) {
    const msg = '升级包内容不像是 TestSecScan GUI 安装包（缺少 resources/app.asar 或主程序），已取消升级。'
    stage(new Error(msg), 'validate')
    fs.rmSync(staging, { recursive: true, force: true })
    throw new Error(msg)
  }

  // ④ 写 pending.json
  const pending: PendingUpdate = {
    version: opts.version,
    form: opts.form || 'portable',
    sha256: actualSha,
    stagedAt: new Date().toISOString(),
    fileName: path.basename(pkg.zipPath),
  }
  writeJsonFile(pendingPath(root), pending)

  return { stagedDir: staging, files: extracted.files, bytes: extracted.bytes, sha256: actualSha, pending }
}

// ============================================================
// 拉起更新器
// ============================================================

export interface UpdaterLaunchOptions {
  /** 安装根 */
  root: string
  /** 更新器可执行文件名（默认 TestSecScanUpdater.exe） */
  updaterName: string
  /** 需等待退出的进程 PID（当前 GUI） */
  waitPid: number
  /** 替换完成后要拉起的程序（默认安装根下的 GUI 主程序） */
  restartExe?: string
  /** 替换前需停止的进程名列表（同机部署的 Go 三端） */
  stopProcesses?: string[]
  /** 替换后需启动的进程名列表 */
  startProcesses?: string[]
}

/**
 * 构造更新器的命令行参数（纯函数，便于单测断言）。
 *
 * 参数用 `--k=v` 形态而非位置参数：更新器需要解析可选参数，位置参数很容易错位。
 */
export function buildUpdaterArgs(opts: UpdaterLaunchOptions): string[] {
  const args = [
    `--root=${opts.root}`,
    `--staging=${stagingDir(opts.root)}`,
    `--pending=${pendingPath(opts.root)}`,
    `--wait-pid=${opts.waitPid}`,
  ]
  if (opts.restartExe) args.push(`--restart=${opts.restartExe}`)
  if (opts.stopProcesses?.length) args.push(`--stop=${opts.stopProcesses.join(',')}`)
  if (opts.startProcesses?.length) args.push(`--start=${opts.startProcesses.join(',')}`)
  return args
}

/** 从 staging 里找更新器；没有则回退到安装根下的那个 */
export function resolveUpdaterSource(root: string, updaterName: string, staging?: string): string | null {
  const candidates = [
    staging ? path.join(staging, updaterName) : '',
    path.join(root, updaterName),
  ].filter(Boolean)
  for (const c of candidates) {
    try {
      if (fs.statSync(c).isFile()) return c
    } catch { /* 试下一个 */ }
  }
  return null
}

/**
 * 把更新器复制到临时目录并以分离进程启动。
 *
 * 为什么复制到临时目录（重要）：
 *   1. 直接运行根目录里的更新器，它自己就占用了根目录文件，替换根目录时又要处理"替换自己"；
 *   2. staging 里可能带着**新版本更新器**，用临时副本运行即可让更新器自升级随包完成。
 *
 * @returns 启动后的进程 PID；更新器缺失时抛错
 */
export function launchUpdater(opts: UpdaterLaunchOptions): number {
  const source = resolveUpdaterSource(opts.root, opts.updaterName, stagingDir(opts.root))
  if (!source) {
    throw new Error(
      `未找到独立更新器 ${opts.updaterName}。免安装版升级需要它来完成文件替换` +
      `（安装根应包含该文件；若使用旧版安装包，请改用安装版升级流程）。`,
    )
  }

  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-update-'))
  const tmpExe = path.join(tmpDir, opts.updaterName)
  fs.copyFileSync(source, tmpExe)
  try { fs.chmodSync(tmpExe, 0o755) } catch { /* Windows 上无意义 */ }

  const args = buildUpdaterArgs(opts)
  const child = spawn(tmpExe, args, {
    detached: true,
    stdio: 'ignore',
    windowsHide: true,
    cwd: tmpDir,
  })
  child.unref()
  return child.pid ?? -1
}

// ============================================================
// 清理
// ============================================================

/**
 * 清理升级残留：`.old`（旧版遗留）/ `.trash`（本版临时让位）、staging、已应用的包体与校验文件。
 *
 * 什么时候能安全清理：**更新器已经完成替换并退出之后**（即本次启动时检测到
 * `applied.json` 里的版本已经等于当前运行版本）。此时那些文件不再被任何进程占用。
 *
 * 2026-11-10 起升级不再保留 `.old` 备份，但历史版本留下的 `.old*` 仍要清掉（否则用户
 * 机器上会一直堆着旧二进制）；同时清理本次替换失败时残留的 `.trash.<时间戳>`。
 */
export function cleanupResiduals(
  root: string,
  opts: { removeApplied: boolean; trash?: string[]; movedOld?: string[] },
): string[] {
  const removed: string[] = []
  const tryRemove = (p: string, recursive = true) => {
    try {
      if (!fs.existsSync(p)) return
      fs.rmSync(p, { recursive, force: true })
      removed.push(path.relative(root, p) || p)
    } catch { /* 仍被占用则留到下次启动再清 */ }
  }

  tryRemove(stagingDir(root))

  // 更新器写进 applied.json 的显式路径（正常流程下它已自行删过一遍，这里是迟到清理）
  for (const p of [...(opts.trash || []), ...(opts.movedOld || [])]) {
    if (p) tryRemove(p, false)
  }

  // 兜底扫描：历史 .old / 本次 .trash 可能散落在子目录（resources/ 等），
  // 只扫根目录会漏掉绝大多数 exe/dll 的备份。
  const isResidual = (name: string): boolean =>
    /\.old(?:\.\d+)?$/.test(name) || /\.trash\.\d+$/.test(name)
  const walk = (dir: string): void => {
    let entries: Array<{ name: string; isDirectory: () => boolean; isFile: () => boolean }>
    try {
      entries = fs.readdirSync(dir, { withFileTypes: true })
    } catch {
      return
    }
    for (const ent of entries) {
      const full = path.join(dir, ent.name)
      if (ent.isDirectory()) {
        if (path.resolve(full) === path.resolve(updateDir(root))) continue // staging 已单独处理
        walk(full)
        continue
      }
      if (ent.isFile() && isResidual(ent.name)) tryRemove(full, false)
    }
  }
  walk(root)
  // 旧版曾把备份集中放在 .update/old
  tryRemove(path.join(updateDir(root), 'old'))

  if (opts.removeApplied) {
    tryRemove(path.join(root, PORTABLE_PACKAGE_NAME), false)
    tryRemove(path.join(root, PORTABLE_SHA_NAME), false)
    tryRemove(pendingPath(root), false)
    tryRemove(appliedPath(root), false)
    tryRemove(errorPath(root), false)
  }
  return removed
}

/** 记录一次升级失败（供下次启动展示） */
export function recordUpdateError(root: string, stage: string, err: unknown): void {
  const message = err instanceof Error ? err.message : String(err)
  try {
    writeJsonFile(errorPath(root), { at: new Date().toISOString(), stage, message } satisfies UpdateError)
  } catch { /* 写不进去也不该让主流程崩 */ }
}

/** 清除失败记录（用户已查看/处理） */
export function clearUpdateError(root: string): void {
  try { fs.rmSync(errorPath(root), { force: true }) } catch { /* ignore */ }
}
