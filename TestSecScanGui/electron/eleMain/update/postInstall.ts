/**
 * eleMain/update/postInstall.ts —— 安装版「先安装 → 装完核对 → 按需分发」（2026-11-13）
 *
 * ============================================================================
 * 为什么需要这个模块
 * ============================================================================
 * 旧流程（错误）：点「立即升级」→ GUI 先让控制器「下发到所有节点」→ 再启动安装包。
 * 时序上是荒谬的 —— 新版本 GUI 还没装到机器上，哪儿来的新版控制器/扫描节点/AiAgent 包可以下发？
 * 用户看到的报障现象就是「安装版提示正在下发到各节点，但这时候根本没装」。
 *
 * 新流程（安装版专属；免安装版仍是控制器先分发、GUI 后应用）：
 *   ① GUI 把安装包复制到 %TEMP%（不放在安装根里，见下）→ 写标记 → 静默运行安装器 → 退出；
 *   ② 安装器覆盖安装（复用原安装路径）→ 拉起新版本 GUI；
 *   ③ 新版本 GUI 启动时读标记 → **按包内 manifest 核对三端 hash**（安装包自带预期值）
 *      → 不一致就用 selfpush 分发给控制器 / 全部扫描节点 / 全部 AiAgent
 *      → 让收到新包的节点重启生效 → 最后通知控制器「可以重启自己了」；
 *   ④ 清标记。
 *
 * ============================================================================
 * 标记与提示文件放在哪里（关键，踩过）
 * ============================================================================
 *   - 提示文件 `%TEMP%\TestSecScan-install-root.txt`：告诉安装器「装回原路径」。
 *     放 %TEMP% 是因为安装器会 `RMDir /r $INSTDIR`；而且它是 UTF-16LE + BOM，
 *     中文/带空格的路径都能被 NSIS 的 FileReadUTF16LE 原样读出（`/D=` 参数做不到）。
 *   - 标记 `<root>/GuiConfig/update/post-install.json`（并复制一份到 %TEMP%）：
 *     root 通常是用户数据目录（perMachine 装到 Program Files 时 GUI 会回退到
 *     %APPDATA%\TestSecScan）；如果 root 恰好就是安装根（用户目录可写），安装器升级时会把
 *     `$INSTDIR` 里的东西整体移走，此时靠 %TEMP% 那份兜底。
 *
 * 本文件**不得 import electron**（单测在纯 Node 下跑，依赖全部注入）。
 */
import fs from 'fs'
import os from 'os'
import path from 'path'
import { spawn } from 'child_process'
import { ensureComponentsReleased, type ReleaseResult } from '../components/release'
import type { CheckReport, ComponentReport } from '../selfpush/types'

/** 标记文件名（GuiConfig/update 下与 %TEMP% 下同名） */
export const POST_INSTALL_FILE = 'post-install.json'
/** 安装路径提示文件名（%TEMP% 下，NSIS 侧同名读取） */
export const INSTALL_ROOT_HINT = 'TestSecScan-install-root.txt'
/** 安装器阶段日志（installer.nsh 的 TssLog 写入；GUI 诊断静默安装失败原因用） */
export const INSTALLER_LOG = 'TestSecScan-setup.log'
/** 允许的最大启动核对次数（防止"装完就崩"反复重试） */
const MAX_ATTEMPTS = 3

export interface PostInstallState {
  /** 本次要安装到的版本（= 新 GUI 的 app.getVersion()） */
  Version: string
  Form: string
  At: string
  /** 已尝试核对次数（成功清标记前一直累加） */
  Attempts?: number
  /** %TEMP% 安装包副本路径（2026-11-14）：静默安装失败时第 2 次重试改弹向导重跑它 */
  SetupPath?: string
}

export interface PostInstallDeps {
  root: string
  /** 当前运行版本（app.getVersion()） */
  selfVersion: () => string
  log: (msg: string) => void
  /** 包内 components 目录（resources/components） */
  bundleDir: () => string | null
  /** 跑一轮三端核对/分发，返回报告 */
  runSelfPush: () => Promise<CheckReport>
  /** 发一帧给控制器（MainGui 通道，Data 自动包裹） */
  send: (cmd2: string, target: string, data: unknown) => boolean
  isConnected: () => boolean
  /** 通知控制器「GUI 已完成核对分发，可以重启自己」 */
  notifyController: (version: string) => boolean
  /** 等待 TCP 连上的总超时（默认 3 分钟） */
  connectTimeoutMs?: number
}

let deps: PostInstallDeps | null = null

export function initPostInstall(d: PostInstallDeps): void {
  deps = d
}

function need(): PostInstallDeps {
  if (!deps) throw new Error('postInstall 模块尚未初始化（请先调用 initPostInstall）')
  return deps
}

function log(msg: string): void {
  if (deps?.log) deps.log(msg)
  else console.log('[postInstall]', msg)
}

// ============================================================
// 标记读写
// ============================================================

/** 主标记位置（root 可能是安装根，也可能是用户数据目录） */
export function postInstallPath(root: string): string {
  return path.join(root, 'GuiConfig', 'update', POST_INSTALL_FILE)
}

/** 兜底标记位置（%TEMP%）：安装根被整体替换时仍然存活 */
export function tempMarkerPath(): string {
  return path.join(os.tmpdir(), POST_INSTALL_FILE)
}

function readJson(p: string): PostInstallState | null {
  try {
    const raw = fs.readFileSync(p, 'utf-8')
    const obj = JSON.parse(raw)
    if (!obj || typeof obj !== 'object') return null
    return obj as PostInstallState
  } catch {
    return null
  }
}

function writeJson(p: string, st: PostInstallState): void {
  try {
    fs.mkdirSync(path.dirname(p), { recursive: true })
    fs.writeFileSync(p, JSON.stringify(st, null, 2), 'utf-8')
  } catch (e: any) {
    log(`写标记失败（不影响安装）：${p} ${e?.message || e}`)
  }
}

/** 读标记：先看 root，再看 %TEMP%（两处都写，任一处存活即可） */
export function readPostInstall(root: string): PostInstallState | null {
  return readJson(postInstallPath(root)) || readJson(tempMarkerPath())
}

/** 写标记：两处都写 */
export function writePostInstall(root: string, st: PostInstallState): void {
  writeJson(postInstallPath(root), st)
  writeJson(tempMarkerPath(), st)
}

/** 清标记：两处都清 */
export function clearPostInstall(root: string): void {
  for (const p of [postInstallPath(root), tempMarkerPath()]) {
    try { fs.rmSync(p, { force: true }) } catch { /* ignore */ }
  }
}

/**
 * 写「原安装路径」提示文件给 NSIS 安装器（UTF-16LE + BOM + CRLF）。
 *
 * 为什么不用 `/D=` 参数：NSIS 的 `/D=` 必须是命令行最后一个且不能带引号，
 * 而 Node 的 spawn 会给含空格的参数自动加引号 ⇒ `C:\Program Files\...` 必然解析出错。
 * 用文件传递对空格/中文完全免疫。
 */
export function writeInstallRootHint(installRoot: string): string {
  const p = path.join(os.tmpdir(), INSTALL_ROOT_HINT)
  try {
    // BOM 让 NSIS 的 FileReadUTF16LE 明确按 UTF-16LE 解码
    const body = '\uFEFF' + installRoot + '\r\n'
    fs.writeFileSync(p, Buffer.from(body, 'utf16le'))
    return p
  } catch (e: any) {
    log(`写安装路径提示文件失败（安装器会退回读注册表）：${e?.message || e}`)
    return ''
  }
}

// ============================================================
// 安装器阶段日志 + 失败自愈（2026-11-14）
// ============================================================

/** 安装器阶段日志路径（installer.nsh 的 TssLog 持续 append） */
export function installerLogPath(): string {
  return path.join(os.tmpdir(), INSTALLER_LOG)
}

/**
 * 读安装器日志尾部（最多 tailLines 行）。
 *
 * 编码自适应：Unicode NSIS 的 FileWrite 写 UTF-16LE（无 BOM），ANSI 构建写 ANSI；
 * 用「是否含零字节」判定，判定不了就按 utf-8 解并忽略坏字符。
 * logFile 参数供测试注入临时文件（默认 %TEMP%\TestSecScan-setup.log）。
 */
export function readInstallerLogTail(tailLines = 8, logFile = installerLogPath()): string {
  const p = logFile
  try {
    if (!fs.existsSync(p)) return ''
    const fd = fs.openSync(p, 'r')
    try {
      const size = fs.fstatSync(fd).size
      const start = Math.max(0, size - 8192)
      const buf = Buffer.alloc(size - start)
      fs.readSync(fd, buf, 0, buf.length, start)
      let text: string
      if (buf.length >= 2 && buf[1] === 0x00 && buf[0] !== 0x00) {
        // UTF-16LE（无 BOM）：奇偶位置出现零字节即视为 Unicode
        text = buf.toString('utf16le')
      } else {
        text = buf.toString('utf-8')
      }
      const lines = text.split(/\r?\n/).filter((l) => l.trim().length > 0)
      return lines.slice(-tailLines).join(' | ')
    } finally {
      fs.closeSync(fd)
    }
  } catch (e: any) {
    log(`读安装器日志失败（不影响后续流程）：${e?.message || e}`)
    return ''
  }
}

/**
 * 以**安装向导**形态重跑安装器（不带 /S）：静默安装失败后的自愈路径。
 * 经 `cmd /c start` 走 ShellExecute 语义（未提权也能正确触发 UAC）。
 * ★ 必须 windowsVerbatimArguments 手工拼命令行 —— Node 会把参数数组里的内嵌引号
 *   转义成 \"，cmd.exe 不认（详见 updater.ts applyInstaller 的注释，2026-11-14 实测）。
 */
export function relaunchInstallerWizard(setupPath: string): boolean {
  try {
    if (!fs.existsSync(setupPath)) return false
    const child = spawn('cmd.exe', [`/s /c start "" "${setupPath}" --updated`], {
      detached: true, stdio: 'ignore', windowsHide: true, windowsVerbatimArguments: true,
    })
    child.unref()
    return true
  } catch (e: any) {
    log(`改弹安装向导失败：${e?.message || e}`)
    return false
  }
}

// ============================================================
// 装完核对 + 分发
// ============================================================

/** 等待 TCP 连上（安装后控制器可能也正在重启） */
async function waitConnected(d: PostInstallDeps): Promise<boolean> {
  if (d.isConnected()) return true
  const deadline = Date.now() + (d.connectTimeoutMs ?? 3 * 60_000)
  while (Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 2000))
    if (d.isConnected()) return true
  }
  return false
}

/** 需要重启才能让待应用包生效的目标（拿到推送成功的那部分） */
export function nodesToRestart(report: CheckReport): ComponentReport[] {
  const items = Array.isArray(report?.items) ? report.items : []
  return items.filter((i) =>
    i.component !== 'controller' &&
    !!i.target &&
    (i.status === 'pushed' || i.status === 'pending'),
  )
}

function nodeTypeOf(component: string): string {
  return component === 'aiagent' ? 'ai' : 'scan'
}

/**
 * 安装完成后的核对与分发（安装版专属；没有标记时直接返回）。
 *
 * 返回值仅用于日志/测试断言，调用方（main.ts）不需要处理失败：
 * 失败时标记保留，下次启动会再试（最多 MAX_ATTEMPTS 次）。
 */
export async function runInstallerPostInstall(): Promise<{ ran: boolean; ok: boolean; message?: string }> {
  const d = need()
  const st = readPostInstall(d.root)
  if (!st) return { ran: false, ok: true }

  const cur = d.selfVersion()
  if (st.Version && cur && st.Version !== cur) {
    // 装完却没有变成新版本：多半安装被拒绝/被杀软拦了。保留标记让下次启动再核一次，
    // 但不无限重试 —— 否则每次启动都白跑一轮分发。
    // 2026-11-14 起带出自愈与诊断：
    //   - 读 installer.nsh 的阶段日志尾部，把静默安装失败的原因带出来（上抛升级面板）；
    //   - 第 2 次起且标记里有 SetupPath → 改弹**安装向导**重跑（用户可见、可手动完成）；
    //   - 第 3 次（上限）→ 清标记交给用户手工处理。
    const attempts = (st.Attempts || 0) + 1
    writePostInstall(d.root, { ...st, Attempts: attempts })
    const tail = readInstallerLogTail()
    const msg = `安装标记要求 ${st.Version}，当前仍是 ${cur}（第 ${attempts} 次）` + (tail ? `；安装器日志：${tail}` : '')
    log(msg)
    if (attempts >= MAX_ATTEMPTS) {
      clearPostInstall(d.root)
      log('安装未生效且已重试到上限，清掉标记（请手工重装）')
      return { ran: true, ok: false, message: `${msg}；已重试到上限，请手工重装` }
    }
    if (attempts >= 2 && st.SetupPath) {
      const relaunched = relaunchInstallerWizard(st.SetupPath)
      log(relaunched
        ? '静默安装未生效，已改弹安装向导重跑（请在新窗口完成安装）'
        : '静默安装未生效且改弹向导失败（安装包副本不存在？请手工重装）')
      return { ran: true, ok: false, message: `${msg}；已改弹安装向导` }
    }
    return { ran: true, ok: false, message: msg }
  }

  log(`检测到安装完成标记（${st.Version || cur}），开始核对三端 hash`)
  writePostInstall(d.root, { ...st, Version: cur, Attempts: st.Attempts || 0 })

  // ① 按包内 manifest 核对/修复三端文件（"打包预期的 hash"）
  let rel: ReleaseResult | null = null
  const dir = d.bundleDir()
  if (dir) {
    try {
      rel = await ensureComponentsReleased(d.root, dir)
      const fixed = rel.released.length ? `已重新释放：${rel.released.join('、')}` : '全部一致'
      log(`包内 manifest 核对（${rel.bundleVersion || '未知版本'}）：${fixed}` +
        (rel.message ? `；${rel.message}` : ''))
    } catch (e: any) {
      log(`按 manifest 核对三端失败：${e?.message || e}`)
    }
  } else {
    log('包内没有 components 清单（开发态/老包），跳过 manifest 核对')
  }

  // ② TCP 就绪（控制器也可能刚重启）
  if (!(await waitConnected(d))) {
    const msg = '控制器未连接，本次跳过三端核对分发（保留标记，下次启动重试）'
    log(msg)
    writePostInstall(d.root, { ...st, Version: cur, Attempts: (st.Attempts || 0) + 1 })
    return { ran: true, ok: false, message: msg }
  }

  // ③ 核对 + 分发（selfpush 内部：取端上 hash → 比本地包 → 不一致则推送并复验）
  let report: CheckReport | null = null
  try {
    report = await d.runSelfPush()
  } catch (e: any) {
    log(`三端核对/分发失败：${e?.message || e}`)
  }

  // ④ 收到新包的节点要重启才生效（跑着的进程还是旧 exe）
  const targets = report ? nodesToRestart(report) : []
  for (const t of targets) {
    const ok = d.send('RestartNode', '', { NodeUuid: t.target, NodeType: nodeTypeOf(t.component) })
    log(`下发节点重启（${t.component}/${t.targetName || t.target}）：${ok ? '已发送' : '发送失败'}`)
  }

  // ⑤ 最后通知控制器（它自己也可能有待应用包，由控制器决定重启时机）
  const notified = d.notifyController(cur)
  log(`已通知控制器 GUI 核对分发完成：${notified ? '成功' : 'TCP 未就绪，稍后由兜底重试'}`)

  if (notified) clearPostInstall(d.root)
  else writePostInstall(d.root, { ...st, Version: cur, Attempts: (st.Attempts || 0) + 1 })

  const summary = report
    ? `核对完成：${report.items.map((i) => `${i.component}/${i.status}`).join(' ')}`
    : '核对未完成'
  return { ran: true, ok: notified, message: summary }
}

/** 供测试重置 */
export function __resetPostInstall(): void {
  deps = null
}
