/**
 * guiLog.ts —— GUI 主进程日志文件（2026-09-21 新增）
 *
 * 为什么需要：GUI 此前**只往控制台打日志**，打包发给用户后，用户机器上出的问题
 * （尤其 F12 控制台里的报错、主进程异常、渲染进程崩溃）事后完全无从排查。
 *
 * 落点：`<根目录>/log/gui-system-YYYY-MM-DD.log`（按天滚动，**同步 append**）。
 * 文件名与收集契约 `<端>-<种类>-<日期>.log` 对齐（见 eleMain/nodeLog.ts）。
 *
 * 审计日志（2026-09-22 新增）：`<根目录>/log/gui-audit-YYYY-MM-DD.log`，一行一个 JSON 事件
 * （谁/何时/动作/目标/结果），与系统日志**分开存**——审计记录不能被系统噪声淹没，也不该被
 * 一起滚动清理；但两者走**同一条收集链路**（控制器按 `<端>-<种类>-<日期>.log` 命名收集，
 * 见 Go 侧 TestSecTcpSec/nodelog）。
 * 根目录 = 打包后是 exe 所在目录、开发时是 cwd（与 main.ts 的 getRootDir 一致），
 * 与控制器/扫描节点/AiAgent 的 log 目录同级，便于一次性收集。
 *
 * 覆盖范围（按"最需要排查的优先"）：
 *   1. 主进程 uncaughtException / unhandledRejection（含堆栈）；
 *   2. **渲染进程 console 的 warning/error**——即用户 F12 里看到的那类报错（含来源文件与行号）；
 *   3. 渲染进程崩溃/无响应、子进程崩溃（render-process-gone / child-process-gone / unresponsive）；
 *   4. 主进程里既有的 console.error / console.warn（包装后一并落盘，不改调用点）。
 *
 * 注意：日志写入是**同步 append**，且失败绝不影响主流程——日志不能反过来把程序搞挂。
 */
import path from 'path'
import fs from 'fs'

type Level = 'INFO' | 'WARN' | 'ERROR'

let logFilePath = ''
let currentDate = ''
let installed = false

/** 本地时间戳（与三端 Go 日志格式一致：`YYYY-MM-DD HH:mm:ss.SSS`）。
 *  不能用 toISOString()——那是 UTC，日志时间会比操作者看到的本地时间差好几个小时。 */
function nowStamp(): string {
  const d = new Date()
  const p = (n: number, w = 2): string => String(n).padStart(w, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ` +
         `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}.${p(d.getMilliseconds(), 3)}`
}

/** 本地日期（用于按天滚动文件名） */
function today(): string {
  const d = new Date()
  const p = (n: number): string => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

/**
 * 按天滚动：跨天时换文件路径。
 *
 * 写入用**同步 append**（不是 WriteStream）：日志收集要在任意时刻读"文件全文"，
 * 而 WriteStream 有内部缓冲 —— 读文件会少最后几行且看不出少了。GUI 的日志量很小
 * （启动横幅 + 警告 + 报错），同步写的代价可以忽略。
 */
function ensureLogPath(): string {
  const date = today()
  if (logFilePath && date === currentDate) return logFilePath
  try {
    const dir = path.join(dirRootForAudit, 'log')
    fs.mkdirSync(dir, { recursive: true })
    logFilePath = path.join(dir, `gui-system-${date}.log`)
    currentDate = date
  } catch (e) {
    logFilePath = ''
  }
  return logFilePath
}

function write(level: Level, tag: string, args: unknown[]): void {
  const ts = nowStamp()
  const text = args.map(a => {
    if (a instanceof Error) return `${a.message}\n${a.stack || ''}`
    if (typeof a === 'string') return a
    try { return JSON.stringify(a) } catch { return String(a) }
  }).join(' ')
  const line = `[${ts}] [${level}] [${tag}] ${text}\n`
  const p = ensureLogPath()
  if (p) { try { fs.appendFileSync(p, line) } catch { /* 忽略 */ } }
}

export function guiLogInfo(tag: string, ...args: unknown[]): void { write('INFO', tag, args) }
export function guiLogWarn(tag: string, ...args: unknown[]): void { write('WARN', tag, args) }
export function guiLogError(tag: string, ...args: unknown[]): void { write('ERROR', tag, args) }

// ============================================================================
// 错误崩溃日志（2026-09-25 新增）：独立文件 `<根目录>/log/gui-crash-<日期>.log`
//
// 与系统日志分离（Go 三端同日改为独立 crash 文件）：崩溃现场（未捕获异常/拒绝、渲染进程
// 与子进程崩溃）是排障最关键又最少发生的内容，混在系统日志里既难找、也容易被按天清理掉。
// 文件名遵循收集契约 `<端>-crash-<日期>.log`（nodelog.KindCrash），随系统日志同一条链路
// 按天收集/打包。写入仍是**同步 append**、失败静默——崩溃兜底绝不能二次抛错。
// ============================================================================

let crashFilePath = ''
let crashFileDate = ''

function ensureCrashPath(): string {
  const date = today()
  if (crashFilePath && date === crashFileDate) return crashFilePath
  try {
    const dir = path.join(dirRootForAudit, 'log')
    fs.mkdirSync(dir, { recursive: true })
    crashFilePath = path.join(dir, `gui-crash-${date}.log`)
    crashFileDate = date
  } catch {
    crashFilePath = ''
  }
  return crashFilePath
}

/** 写一条崩溃记录（追加 + 立即落盘语义：同步 append） */
export function guiLogCrash(tag: string, ...args: unknown[]): void {
  const ts = nowStamp()
  const text = args.map(a => {
    if (a instanceof Error) return `${a.message}
${a.stack || ''}`
    if (typeof a === 'string') return a
    try { return JSON.stringify(a) } catch { return String(a) }
  }).join(' ')
  const line = `[${ts}] [CRASH] [${tag}] ${text}
`
  const p = ensureCrashPath()
  if (p) { try { fs.appendFileSync(p, line) } catch { /* 忽略 */ } }
}

// ============================================================================
// 审计日志（2026-09-22 新增）：独立文件、一行一个 JSON 事件
// ============================================================================

/** 审计动作（跨端统一取值，与 Go 侧 AuditAction* 常量对齐） */
export type AuditAction =
  | 'login' | 'logout' | 'config_change' | 'task_create' | 'task_start' | 'task_stop'
  | 'task_delete' | 'poc_change' | 'node_change' | 'key_change' | 'plugin_change'
  | 'log_download' | 'other'

/** 审计结果（与 Go 侧 AuditResult* 常量对齐） */
export type AuditResult = 'ok' | 'fail' | 'denied' | 'skipped'

/** 一条审计事件（字段名与 Go 侧 AuditEvent 一致：磁盘格式四端统一） */
export interface AuditEvent {
  Time: string
  End: string
  Actor: string
  Action: string
  Target?: string
  Result: string
  IP?: string
  Detail?: string
}

let auditFilePath = ''
let auditCurrentDate = ''

/** initGuiLog 记录的根目录（审计日志与系统日志同目录） */
let dirRootForAudit = ''

/**
 * 按天滚动审计文件路径（跨天换文件）。
 *
 * 与系统日志同款：写入用**同步 append**（不是 WriteStream）。日志收集要在任意时刻读
 * "文件全文"，而 WriteStream 有内部缓冲 —— 读文件会少最后几行且看不出少了。
 */
function ensureAuditPath(): string {
  const date = today()
  if (auditFilePath && date === auditCurrentDate) return auditFilePath
  try {
    const dir = path.join(dirRootForAudit, 'log')
    fs.mkdirSync(dir, { recursive: true })
    auditFilePath = path.join(dir, `gui-audit-${date}.log`)
    auditCurrentDate = date
  } catch {
    auditFilePath = '' // 磁盘满/无权限：放弃文件审计，不影响运行
  }
  return auditFilePath
}

/**
 * 写一条审计事件（同步 append，失败绝不影响主流程）。
 *
 * 用法：`guiAudit({ Actor: 'local', Action: 'log_download', Target: '2026-09-21', Result: 'ok' })`
 */
export function guiAudit(ev: Partial<AuditEvent> & { Action: AuditAction | string }): void {
  const detail = ev.Detail === undefined ? undefined : String(ev.Detail).replace(/[\r\n]+/g, ' ')
  const full: AuditEvent = {
    Time: ev.Time || nowStamp(),
    End: 'gui',
    Actor: ev.Actor || 'local',
    Action: String(ev.Action || 'other'),
    Result: ev.Result || 'ok',
  }
  if (ev.Target) full.Target = ev.Target
  if (ev.IP) full.IP = ev.IP
  if (detail) full.Detail = detail
  try {
    const p = ensureAuditPath()
    if (p) fs.appendFileSync(p, JSON.stringify(full) + '\n')
  } catch { /* 忽略：审计写失败不能拖垮业务 */ }
}

/** 审计日志文件路径（供收集侧枚举/展示） */
export function guiAuditPath(): string { return auditFilePath }

export function guiLogPath(): string { return logFilePath }

/**
 * 初始化：确定日志文件、写启动横幅、包装 console.error/warn、装主进程异常钩子。
 * 必须在 main 早期调用一次（根目录解析完成后）。
 */
export function initGuiLog(rootDir: string): void {
  if (installed) return
  installed = true
  dirRootForAudit = rootDir
  try {
    const dir = path.join(rootDir, 'log')
    fs.mkdirSync(dir, { recursive: true })
    logFilePath = path.join(dir, `gui-system-${today()}.log`)
    currentDate = today()
  } catch (e) {
    // 兜底到用户目录，仍失败则只保留控制台
    try {
      const dir = path.join(require('electron').app.getPath('userData'), 'log')
      fs.mkdirSync(dir, { recursive: true })
      logFilePath = path.join(dir, `gui-system-${today()}.log`)
      currentDate = today()
    } catch { logFilePath = '' }
  }

  // 启动横幅：便于确认"这份日志是哪个版本、哪个路径下跑出来的"
  let version = ''
  try { version = require('electron').app.getVersion() } catch { /* 忽略 */ }
  write('INFO', 'GUI', [
    '启动：pid=' + process.pid,
    'electron=' + process.versions.electron,
    'chrome=' + process.versions.chrome,
    'node=' + process.versions.node,
    'appVersion=' + version,
    'rootDir=' + rootDir,
  ])

  // 包装 console.error / console.warn：既有调用点一行都不用改就能落盘
  const origError = console.error.bind(console)
  const origWarn = console.warn.bind(console)
  console.error = (...a: unknown[]): void => { write('ERROR', 'console', a); origError(...a) }
  console.warn = (...a: unknown[]): void => { write('WARN', 'console', a); origWarn(...a) }

  // 主进程未捕获异常 / 未处理的 Promise 拒绝
  // （双写：系统日志留全量上下文，crash 文件单独沉淀崩溃现场——2026-09-25）
  process.on('uncaughtException', (err: Error) => {
    write('ERROR', 'uncaughtException', [err])
    guiLogCrash('uncaughtException', err)
  })
  process.on('unhandledRejection', (reason: unknown) => {
    write('ERROR', 'unhandledRejection', [reason instanceof Error ? reason : String(reason)])
    guiLogCrash('unhandledRejection', reason instanceof Error ? reason : String(reason))
  })
}

/**
 * 给窗口挂上渲染进程侧的日志采集：
 *  - console-message：把 F12 控制台里的 warning/error（含来源文件:行号）写进日志文件；
 *  - render-process-gone / unresponsive：渲染进程崩溃或卡死；
 *  - 另外挂 app 级 child-process-gone（GPU/工具进程崩溃）。
 */
export function attachWindowLogging(win: Electron.BrowserWindow): void {
  try {
    // 2026-10-14：崩溃类日志**必须带窗口标识**。此前只写 details，而一个进程里有多个
    // BrowserWindow（主窗口 + 启动即预创建的隐藏取色窗口 + 许可/报告窗口），
    // 用户报障时无法判断"是谁崩了"——判断不了就没法定位（是主界面还是隐藏窗口）。
    const wid = (() => { try { return `win#${win.id}` } catch { return 'win#?' } })();
    // Electron 22：level 0=verbose 1=info 2=warning 3=error
    win.webContents.on('console-message', (_e: unknown, level: number, message: string, line: number, sourceId: string) => {
      if (level >= 2) {
        write(level >= 3 ? 'ERROR' : 'WARN', 'renderer', [`${wid} ${message} (${sourceId}:${line})`])
      }
    })
    win.webContents.on('render-process-gone', (_e: unknown, details: unknown) => {
      write('ERROR', 'render-process-gone', [wid, details])
      guiLogCrash('render-process-gone', wid, details)
    })
    win.webContents.on('unresponsive', () => {
      write('ERROR', 'renderer-unresponsive', [`${wid} 渲染进程无响应`])
      guiLogCrash('renderer-unresponsive', `${wid} 渲染进程无响应`)
    })
    win.webContents.on('preload-error', (_e: unknown, preloadPath: string, error: Error) => {
      write('ERROR', 'preload-error', [`${wid} ${preloadPath}: ${error?.message}`, error?.stack || ''])
      guiLogCrash('preload-error', `${wid} ${preloadPath}: ${error?.message}`, error?.stack || '')
    })
  } catch (e) {
    write('WARN', 'attachWindowLogging', [e instanceof Error ? e.message : String(e)])
  }

  try {
    require('electron').app.on('child-process-gone', (_e: unknown, details: unknown) => {
      write('ERROR', 'child-process-gone', [details])
      guiLogCrash('child-process-gone', details)
    })
  } catch { /* 忽略 */ }
}
