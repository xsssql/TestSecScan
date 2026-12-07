/**
 * selfpush/hooks.ts —— 三端核对完成钩子（2026-11-05）
 *
 * 单独成文件的原因：updater.ts 需要知道“安装版 GUI 的三端 selfpush 完成了”，
 * 但 scheduler.ts 静态 import 了 electron（BrowserWindow/ipcMain/shell），
 * 单测直接加载 updater.ts 时会因 `electron` 没有具名导出而失败。
 * 这里只放纯函数注册表，scheduler 与 updater 都只依赖它。
 */
import type { CheckReport } from './types'

const handlers = new Set<(report: CheckReport) => void>()

export function onSelfPushDone(cb: (report: CheckReport) => void): () => void {
  handlers.add(cb)
  return () => { handlers.delete(cb) }
}

export function notifySelfPushDone(report: CheckReport): void {
  for (const cb of handlers) {
    try { cb(report) } catch { /* 钩子异常不影响核对 */ }
  }
}
