/**
 * update/cancel.ts —— 升级包下载「用户主动取消」的唯一错误标识（2026-11-10）
 *
 * ## 为什么单独抽出一个小文件
 * 取消会从三条路径冒出来，必须用**同一个判据**识别：
 *   ① 直连下载：httpClient 的请求被 AbortSignal 中断；
 *   ② 控制器分片下载：等待回执时被中断（controllerTransport.request）；
 *   ③ 排队中的下载：拿到锁时代次已变（updater.downloadPackage）。
 * 判据若各写一份，最典型的漏判是"取消后被当成网络失败，又自动重下一次"。
 *
 * ## 为什么错误信息里带机器可读前缀
 * Electron 的 IPC 只保留 Error 的 message/stack，**自定义属性（如 code）会被丢掉**。
 * 渲染层只能用 message 判断，故把 `E_DOWNLOAD_CANCELLED:` 写进 message；
 * 抬头文案本身仍是给人看的（当前为中文，与升级模块其它主进程错误一致）。
 */

export const DOWNLOAD_CANCELLED_CODE = 'E_DOWNLOAD_CANCELLED'

/** 下载被用户取消（不视为失败，不弹错误框，保留 .part 供下次续传） */
export class DownloadCancelledError extends Error {
  code: string

  constructor(message = '下载已取消') {
    super(`${DOWNLOAD_CANCELLED_CODE}:${message}`)
    this.name = 'DownloadCancelledError'
    this.code = DOWNLOAD_CANCELLED_CODE
  }
}

/** 判定任意异常是否是"用户取消"（instanceof 在跨模块加载/跨进程时会失效，故按三重特征判断） */
export function isDownloadCancelled(err: unknown): boolean {
  if (!err) return false
  const e = err as { name?: string; code?: string; message?: string }
  return e.code === DOWNLOAD_CANCELLED_CODE ||
    e.name === 'DownloadCancelledError' ||
    String(e.message || '').includes(DOWNLOAD_CANCELLED_CODE)
}

/** AbortSignal 已取消时抛错（下载流程的各个 await 之间都要过一遍） */
export function throwIfCancelled(signal?: AbortSignal): void {
  if (signal?.aborted) throw new DownloadCancelledError()
}
