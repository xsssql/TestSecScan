/**
 * nodeLog.ts —— GUI 侧的日志收集应答（2026-09-22 新增）
 *
 * 与 Go 侧 `TestSecTcpSec/nodelog` **同构**（四端镜像，结构体字段名必须一致）。
 *
 * ============================================================================
 * 本端要回答控制器的三个问题
 * ============================================================================
 *  1. `NodeLogList`   —— 你有哪些日志文件？（清单，只 stat 不算哈希）
 *  2. `NodeLogRead`   —— 把这些天/这些种类的日志内容给我
 *  3. `NodeLogDelete` —— 这些文件已收走，可删（**必须带哈希**：本机文件当前哈希与控制器收到的
 *     哈希一致才删，避免把"收集后又写过""根本不是同一份"的文件误删）
 *
 * ============================================================================
 * 为什么 GUI 的日志文件是"同步 append"
 * ============================================================================
 * 快照读取要求"文件内容 == 已经产生的日志"。若日志走 `fs.createWriteStream`（内部有缓冲），
 * 读文件会**少最后几行**且看不出少了。故 `guiLog.ts` 改为 `fs.appendFileSync` 直写
 * （GUI 的日志量很小：只有启动横幅、警告与报错），于是快照天然完整、不需要额外的 flush 机制。
 *
 * 文件名契约（与 Go 侧 `nodelog.ParseLogFileName` 一致）：
 *   `gui-system-<YYYY-MM-DD>.log`、`gui-audit-<YYYY-MM-DD>.log`、`gui-crash-<YYYY-MM-DD>.log`
 */

import fs from 'fs'
import path from 'path'
import crypto from 'crypto'

/** 端标识（与 Go 侧 nodelog.EndGui 一致） */
export const END_GUI = 'gui'
/** 日志种类 */
export const KIND_SYSTEM = 'system'
export const KIND_AUDIT = 'audit'
export const KIND_CRASH = 'crash'

/** 体积上限（与 Go 侧 nodelog.MaxFileBytes / MaxBatchBytes 同值，跨语言镜像）。
 *  2026-09-23 从 8MB/32MB 统一放宽到 200MB（用户明确："8M 完全不够，至少 200mb"）：
 *  真实事故——GUI 当天日志 24.8MB 超 8MB 被静默跳过，下载的包缺 GUI 日志。
 *  帧层上限 300MB、走 zlib 压缩，200MB 文件 base64 后约 267MB 仍在帧上限内。 */
export const MAX_FILE_BYTES = 200 * 1024 * 1024
export const MAX_BATCH_BYTES = 200 * 1024 * 1024

/** 协议指令名（与 Go 侧 nodelog 常量一致） */
export const CMD_LIST = 'NodeLogList'
export const CMD_READ = 'NodeLogRead'
export const CMD_DELETE = 'NodeLogDelete'
export const CMD_LIST_RESULT = 'NodeLogListResult'
export const CMD_READ_RESULT = 'NodeLogReadResult'
export const CMD_DELETE_RESULT = 'NodeLogDeleteResult'
/** GUI → 控制器：删除系统日志列表里某几天的日志（2026-10-13，Go 侧 nodelog.CmdDeleteNodeLogDay）
 *  GUI 是发指令方（渲染层直接发 MainGui），主进程不需要处理它，这里保留常量只为**名称镜像**
 *  （跨语言常量漂移是这类协议最容易踩的坑：两头各写一遍字符串，改一头不报错只静默失效）。 */
export const CMD_DELETE_DAY = 'DeleteNodeLogDay'
export const CMD_DELETE_DAY_RESULT = 'NodeLogDeleteDayResult'

export interface FileInfo {
  End: string
  Kind: string
  Date: string
  Name: string
  Size: number
  Sha256?: string
}

const NAME_RE = /^(ctl|scan|aiagent|gui)-(system|audit|crash)-(\d{4}-\d{2}-\d{2})\.log$/

/** 解析日志文件名（与 Go 侧同一契约）；非约定文件返回 null */
export function parseLogFileName(name: string): { end: string; kind: string; date: string } | null {
  const m = NAME_RE.exec(name)
  if (!m) return null
  return { end: m[1], kind: m[2], date: m[3] }
}

/** 本端日志目录（与系统日志同目录） */
export function guiLogDir(rootDir: string): string {
  return path.join(rootDir, 'log')
}

function sha256(buf: Buffer): string {
  return crypto.createHash('sha256').update(buf).digest('hex')
}

/** 枚举本机日志文件（只认约定文件名，按日期升序） */
export function listGuiLogFiles(rootDir: string): FileInfo[] {
  const dir = guiLogDir(rootDir)
  let names: string[]
  try {
    names = fs.readdirSync(dir)
  } catch {
    return []
  }
  const out: FileInfo[] = []
  for (const name of names) {
    const parsed = parseLogFileName(name)
    if (!parsed) continue
    try {
      const st = fs.statSync(path.join(dir, name))
      if (!st.isFile()) continue
      out.push({ End: parsed.end, Kind: parsed.kind, Date: parsed.date, Name: name, Size: st.size })
    } catch { /* 读不到的跳过 */ }
  }
  out.sort((a, b) => (a.Date === b.Date ? a.Name.localeCompare(b.Name) : a.Date.localeCompare(b.Date)))
  return out
}

/** 读取指定日期/种类的日志内容（base64）。dates/kinds 为空表示不过滤。 */
export function readGuiLogFiles(
  rootDir: string,
  dates: string[] = [],
  kinds: string[] = []
): { End: string; Files: Array<FileInfo & { Data: string }>; Skipped: string[] } {
  const dir = guiLogDir(rootDir)
  const dateSet = new Set(dates.filter(Boolean))
  const kindSet = new Set(kinds.filter(Boolean))
  const files: Array<FileInfo & { Data: string }> = []
  const skipped: string[] = []
  let total = 0

  for (const f of listGuiLogFiles(rootDir)) {
    if (dateSet.size && !dateSet.has(f.Date)) continue
    if (kindSet.size && !kindSet.has(f.Kind)) continue
    if (f.Size > MAX_FILE_BYTES || total + f.Size > MAX_BATCH_BYTES) {
      skipped.push(f.Name)
      continue
    }
    let buf: Buffer
    try {
      // 同步直写 + 按需重新打开读全文：文件正被本进程追加写也能拿到当前全部内容
      buf = fs.readFileSync(path.join(dir, f.Name))
    } catch {
      skipped.push(f.Name)
      continue
    }
    total += buf.length
    files.push({ ...f, Size: buf.length, Sha256: sha256(buf), Data: buf.toString('base64') })
  }
  return { End: END_GUI, Files: files, Skipped: skipped }
}

/**
 * 删除已收走的日志：**逐项校验哈希**，不一致/不存在一律不删。
 *
 * 当天日志仍在追加写 → 哈希必然与控制器收到的不一致 → 不会被删（这正是我们要的）。
 */
export function deleteGuiLogFiles(
  rootDir: string,
  items: Array<{ Name: string; Sha256: string }> = []
): { End: string; Deleted: string[]; Skipped: string[] } {
  const dir = guiLogDir(rootDir)
  const deleted: string[] = []
  const skipped: string[] = []
  for (const item of items) {
    // 与 Go 侧同口径（2026-09-25）：允许相对子路径但必须仍在日志目录内，且只删契约文件
    const rel = path.normalize(String(item?.Name || ''))
    if (!rel || rel === '.' || rel === '..' || rel.startsWith('..') || path.isAbsolute(rel) || !item?.Sha256) continue
    if (!parseLogFileName(rel)) continue
    const name = rel
    const full = path.join(dir, name)
    let cur = ''
    try {
      cur = sha256(fs.readFileSync(full))
    } catch {
      skipped.push(name) // 不存在 → 视为已清理，不报错
      continue
    }
    if (cur !== item.Sha256) {
      skipped.push(name) // 收集后又被写过 → 不删
      continue
    }
    try {
      fs.unlinkSync(full)
      deleted.push(name)
    } catch {
      skipped.push(name)
    }
  }
  return { End: END_GUI, Deleted: deleted, Skipped: skipped }
}

/**
 * 处理控制器发来的日志收集指令，并**原地回包**。
 *
 * @param rootDir  运行目录（日志在 `<rootDir>/log/`）
 * @param cmd      指令名（CMD_LIST / CMD_READ / CMD_DELETE）
 * @param payload  指令负载（已解析的 Data）
 * @param reqId    请求 ID（控制器放在 Command4，回包必须原样带回，否则控制器无法关联）
 * @param send     回包函数：send(cmd2, cmd4, dataObj)
 * @returns 是否处理了该指令
 */
export function handleNodeLogCommand(
  rootDir: string,
  cmd: string,
  payload: any,
  reqId: string,
  send: (cmd2: string, cmd4: string, data: any) => void
): boolean {
  try {
    if (cmd === CMD_LIST) {
      send(CMD_LIST_RESULT, reqId, { End: END_GUI, Files: listGuiLogFiles(rootDir) })
      return true
    }
    if (cmd === CMD_READ) {
      const res = readGuiLogFiles(rootDir, payload?.Dates || [], payload?.Kinds || [])
      send(CMD_READ_RESULT, reqId, res)
      return true
    }
    if (cmd === CMD_DELETE) {
      const res = deleteGuiLogFiles(rootDir, payload?.Items || [])
      send(CMD_DELETE_RESULT, reqId, res)
      return true
    }
  } catch (e: any) {
    console.error('[nodeLog] 处理日志收集指令失败:', cmd, e?.message || e)
  }
  return false
}
