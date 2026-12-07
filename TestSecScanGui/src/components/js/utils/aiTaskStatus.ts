/**
 * AI 任务状态/进度聚合（TaskList「AI 状态」「AI 进度」列）
 *
 * 2026-09-12 二次修正：旧实现按会话"最活跃状态"单个展示，因 failed 优先级高于 done，
 * 「2 完成 + 1 失败」会错误显示成「3 会话·失败」。现改为按状态计数汇总，且总进度只出一条。
 * 纯函数抽出便于回归测试。
 */

// AI 会话进度条目（与控制器 GetTaskAiProgress 返回结构对应）
import { tt } from './i18nText.ts'
export interface AiProgressItem {
  sessionId: string
  status: string
  lastProgress?: { percent?: number }
  [k: string]: any
}

// 单个会话的「完成度」：终态（完成/失败/终止/拒绝）都算已跑完=100；运行中取上报进度（无则 50）；排队=10
export function aiSessionCompletion(item: AiProgressItem): number {
  switch (item?.status) {
    case 'done': case 'completed':
    case 'failed': case 'stopped': case 'refused':
      return 100
    case 'running': {
      const p = Number(item?.lastProgress?.percent)
      return (!isNaN(p) && p >= 0) ? Math.min(100, Math.max(0, p)) : 50
    }
    case 'queued': case 'pending': case 'outside_window': case 'paused':
      return 10
    default:
      return 0
  }
}

// 状态归一（历史值合并到当前口径）
export function aiNormStatus(s: string): string {
  switch (s) {
    case 'completed': return 'done'
    case 'pending': return 'queued'
    default: return s || 'unknown'
  }
}

// 状态文案
// 这些返回值**只用于展示**（TaskList「AI 状态」列），不参与任何 === 判定，
// 故一律走 tt()（本模块是纯 .ts，没有组件上下文，useI18n() 会抛错）。
export function aiStatusText(s: string): string {
  switch (aiNormStatus(s)) {
    case 'running': return tt('AiTask.Analyzing')
    case 'queued': return tt('AiTask.Queued')
    case 'outside_window': return tt('AiTask.WaitingWindow')
    case 'paused': return tt('AiTask.Paused')
    case 'done': return tt('AiTask.Done')
    case 'failed': return tt('AiTask.Failed')
    case 'stopped': return tt('AiTask.Stopped')
    case 'refused': return tt('AiTask.Refused')
    default: return s || '—'
  }
}

// 状态优先级（越小越优先：运行中 > 排队 > 等待 > 失败 > 完成）
export function aiStatusRank(s: string): number {
  switch (aiNormStatus(s)) {
    case 'running': return 0
    case 'queued': return 1
    case 'outside_window': case 'paused': return 2
    case 'failed': case 'stopped': case 'refused': return 3
    case 'done': return 4
    default: return 5
  }
}

// 计数集合中优先级最高的状态（用于配色）
export function aiHighestStatus(counts: Map<string, number>): string {
  let best = ''
  let bestRank = 99
  counts.forEach((_n, st) => {
    const r = aiStatusRank(st)
    if (r < bestRank) { bestRank = r; best = st }
  })
  return best || 'unknown'
}

function countByStatus(items: AiProgressItem[]): Map<string, number> {
  const counts = new Map<string, number>()
  for (const it of items) {
    const k = aiNormStatus(it?.status)
    counts.set(k, (counts.get(k) || 0) + 1)
  }
  return counts
}

// 任务级 AI 状态聚合：按数量降序汇总各状态计数，如「2 已完成 · 1 失败」。
// 颜色取最高优先级的实际状态（有运行中→运行中；否则失败；否则完成）。
export function aiStatusOf(items: AiProgressItem[]): { label: string; cls: string } {
  if (!items || items.length === 0) return { label: tt('AiTask.NoAi'), cls: 'ai-none' }
  const counts = countByStatus(items)
  const parts = Array.from(counts.entries())
    .sort((a, b) => (b[1] - a[1]) || (aiStatusRank(a[0]) - aiStatusRank(b[0])))
    .map(([st, n]) => `${n} ${aiStatusText(st)}`)
  return { label: parts.join(' · '), cls: 'ai-st-' + aiHighestStatus(counts) }
}

// 任务级 AI 总进度（各会话完成度平均）——只显示一条总进度条
export function aiOverallPercent(items: AiProgressItem[]): number {
  if (!items || items.length === 0) return 0
  const sum = items.reduce((acc, it) => acc + aiSessionCompletion(it), 0)
  return Math.round(sum / items.length)
}

// 总进度条配色状态
export function aiOverallStatus(items: AiProgressItem[]): string {
  if (!items || items.length === 0) return 'pending'
  return aiHighestStatus(countByStatus(items))
}

// ── 任务级 AI 状态持久化字段（webScanTask.AiStatus，2026-09-13 新增） ──
// 与 TaskStatus（POC 扫描节点状态）彻底解耦：0=未触发 1=排队中 2=执行中 3=已完成 4=失败 5=已停止。
// 控制器在任务级会话生命周期各点写入，随 GetTaskList 的 TaskListData 下发。
export function aiTaskStatusIntText(n: number): string {
  switch (Number(n)) {
    case 1: return tt('AiTask.Queued')
    case 2: return tt('AiTask.Running')
    case 3: return tt('AiTask.Done')
    case 4: return tt('AiTask.Failed')
    case 5: return tt('AiTask.StoppedShort')
    case 0: default: return tt('AiTask.NotTriggered')
  }
}

export function aiTaskStatusIntClass(n: number): string {
  switch (Number(n)) {
    case 1: return 'ai-st-queued'
    case 2: return 'ai-st-running'
    case 3: return 'ai-st-done'
    case 4: return 'ai-st-failed'
    case 5: return 'ai-st-stopped'
    case 0: default: return 'ai-none'
  }
}

// TaskList「AI 状态」单元格取值：优先实时会话聚合（信息更丰富，如「2 已完成 · 1 失败」）；
// 无任何会话时回退到控制器持久化的 AiStatus 字段，保证「排队中/执行中」等状态在
// 会话列表尚未拉到时也能显示。两处口径互不覆盖。
//
// 2026-09-13 补充：任务勾了 AI（aiEnabled=true）但会话尚未建立（AiStatus=0）时显示「待启动」，
// 而不是「无 AI」——用户期望看到"已排队等待执行"的语义。
export function aiTaskStatusCell(
  items: AiProgressItem[],
  persistedAiStatus?: number,
  aiEnabled?: boolean
): { label: string; cls: string } {
  const agg = aiStatusOf(items)
  if (agg.cls !== 'ai-none') return agg
  const n = Number(persistedAiStatus)
  if (persistedAiStatus && !isNaN(n) && n !== 0) {
    return { label: aiTaskStatusIntText(n), cls: aiTaskStatusIntClass(n) }
  }
  if (aiEnabled) return { label: tt('AiTask.PendingStart'), cls: 'ai-st-queued' }
  return agg
}

// ── AI 任务错误的"是否弹窗"判据（2026-09-16） ────────────────────────────────
//
// 背景（用户原话）："当这个会话完成或失败的时候不要弹 $alert 这种提示，到处都弹窗提示是非常
// 不友好的，因为现在本身任务会话里面已经有失败的原因了"。
//
// `AiTaskError` 通道有三种来源，**只有"会话根本没建起来"的那两种才需要弹窗**：
//
//	来源                           SessionId  会话里能看见原因吗？  是否弹窗
//	会话终态失败（AiAgent 跑完）      有       能（失败气泡/详情行）    否
//	任务下发失败（startAiTask 报错）  无       不能（没有会话）        是
//	自由会话创建失败（Adhoc）         无       不能（没有会话）        是
//
// 判据取"SessionId 是否为空"而不是任务 ID：任务下发失败时 TaskIde 往往是有值的（来自请求），
// 只有"确实存在过一个会话"才会有 SessionId。**用 SessionId 才能真正区分"有没有别处能展示原因"**。
export interface AiTaskErrorLike {
  SessionId?: string
  TaskIde?: string
  ErrorMsg?: string
}

/** 收到 AiTaskError 时是否应弹窗打断用户 */
export function shouldAlertOnTaskError(d: AiTaskErrorLike | null | undefined): boolean {
  if (!d) return false
  // 会话存在 → 原因在会话里可见（事件流失败气泡 + 详情「失败原因」行）→ 不弹窗
  return !String(d.SessionId || '').trim()
}
