// ============================================================================
// scaLibProgress.ts —— SCA 组件库同步进度条的纯计算（2026-10-29）
// ============================================================================
// 与 ScaLibPanel.vue 解耦：百分比 / 时长 / 体积 / 计数格式化都是纯函数，
// GUI 单测用 node --experimental-strip-types 直接 import，不需要挂 Vue 环境。
//
// 数据口径（控制器 GetScaOfflineStatus）：
//   syncPhase=download 时 syncDone/syncTotal 是**字节数**；
//   其余阶段是**条目数**；syncTotal=0 表示总量未知（画不确定进度条）。
// ============================================================================

/** 百分比：总量未知（<=0）返回 null；done 超出或为负都钳到 0-100。 */
export function scaLibPercent(done: number, total: number): number | null {
  if (!Number.isFinite(total) || total <= 0) return null
  const d = Number.isFinite(done) ? Math.max(0, done) : 0
  return Math.max(0, Math.min(100, Math.round((d / total) * 100)))
}

/** 已用时：mm:ss；超过 1 小时为 h:mm:ss。 */
export function formatElapsed(totalSec: number): string {
  const sec = Number.isFinite(totalSec) ? Math.max(0, Math.floor(totalSec)) : 0
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const s = sec % 60
  const pad = (v: number) => String(v).padStart(2, '0')
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`
}

/** 字节 → 整 MB（字符串，供 i18n 占位符直接使用）。 */
export function formatMB(bytes: number): string {
  const n = Number.isFinite(bytes) ? Math.max(0, bytes) : 0
  return String(Math.round(n / (1 << 20)))
}

/** 字节 → 人类可读（B/KB/MB/GB，1 位小数）。进度条展示"已下载 / 总大小"用：
 *  下载刚开始几十 KB 时不能显示成 "0 MB"，否则用户以为没有进展。 */
export function formatBytes(bytes: number): string {
  const n = Number.isFinite(bytes) ? Math.max(0, bytes) : 0
  if (n < 1024) return `${Math.round(n)} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MB`
  return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

/** 进度条平滑推进的一步：由组件每 150ms 调一次，把显示值朝真实目标逼近。
 *  控制器进度轮询是秒级（一次跳好几 %），直接渲染会一格一格蹦；
 *  这里只向前追、绝不越过真实值，卡住时自然停在目标位置。 */
export function nextDisplayPercent(current: number | null, target: number | null, step = 1): number | null {
  if (target === null || !Number.isFinite(target)) return null
  const t = Math.max(0, Math.min(100, target))
  if (current === null || current >= t) return t
  return Math.min(t, current + Math.max(step, Math.ceil((t - current) / 10)))
}

/** 条目数千分位（字符串，供 i18n 占位符直接使用）。 */
export function formatCount(n: number): string {
  const v = Number.isFinite(n) ? Math.max(0, Math.round(n)) : 0
  return v.toLocaleString('en-US')
}
