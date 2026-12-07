/**
 * src/utils/taskVulnStats.ts —— 任务列表「漏洞统计」列的展示口径（2026-09-17 新增）
 *
 * 背景：任务列表的 危/高/中/低 徽章与「漏洞总数」此前恒为 0（控制器侧 `webScanTask` 的四个列
 * 从建表起就没有任何写入点），于是**任务扫出再多漏洞也显示「暂无漏洞」**。修法是控制器按需聚合
 * `scan_vuln_result`（按 TaskIde × CurrentRank 分组计数）后填进任务行，本模块负责 GUI 侧的展示口径。
 *
 * 为什么单独抽成模块而不是写在 TaskList.vue 里：这是**纯逻辑**，抽出来才能用 `node:test` 钉住语义
 * （仓库惯例，见 `js/utils/aiEventOrigin.ts`）。往组件里写就只能靠人眼核对，而这里的每条规则都
 * 直接决定"用户看到的漏洞数对不对"。
 *
 * 分级口径（**必须与控制器 `conf.VulnRankStats.AddRank` 完全一致**）：
 *   - 活跃等级：4 严重 / 3 高危 / 2 中危 / 1 低危  → 计入四级徽章；计入「活跃漏洞」（= 待修复）
 *   - 信息级：  5 信息（2026-10-28，主机扫描端口/指纹等资产信息派生）→ 单独「信息」徽章；
 *               **不计入**活跃数与漏洞总数（它不是风险发现，是扫描发现的信息展示）
 *   - 人工排除：false 误报 / ignore 已忽略        → **不计入**任何漏洞数（与总览口径一致）
 *   - 已闭环：  fixed 已修复                      → 不计入活跃数（单独展示徽章），但**计入「漏洞总数」**
 *
 * 「漏洞总数」= 危 + 高 + 中 + 低 + 已修复 —— 与控制器总览卡片 `OverviewStats.TotalVulns` 完全同式
 * （用户 2026-09-17 明确要求"列表也含已修复"）。语义是"本任务发现过的有效漏洞"：
 * 漏洞曾被发现过就算（后来修好了也仍是发现），而误报/忽略属人工排除、从来不算。
 * 因此同一任务的「漏洞总数」可能大于四级徽章之和，差额就是「已修复」徽章上的数字。
 *
 * 文案国际化（2026-09-19 修复）：本模块原先**硬编码中文**标签与悬浮说明，导致英文语言下任务列表
 * 仍显示「高 1 中 1」——用户实测报告。现全部改走 `tt()`（非组件模块取文案的唯一入口，见
 * `components/js/utils/i18nText.ts`）。**常量里只存 i18n key，翻译发生在函数内**（渲染时调用），
 * 这样切语言会自动重译，也避免"模块顶层求值把 key 固化"的坑（helper 注释里记过这个真实事故）。
 */

import { tt } from '../components/js/utils/i18nText.ts'

/** 任务行的漏洞统计字段（控制器 `conf.TaskListData` 对应字段） */
export interface TaskVulnFields {
  Critical?: number
  High?: number
  Medium?: number
  Low?: number
  Info?: number
  False?: number
  Ignore?: number
  Fixed?: number
}

/**
 * 活跃漏洞等级取值（控制器 CurrentRank）→ i18n key + 样式类，顺序即展示顺序。
 * Info（信息级）单列在 INFO_STATE_LABELS：展示上是徽章，口径上**不进活跃数/总数**。
 *
 * ⚠️ 中文是单字（危/高/中/低/信），而 `.vuln-level-badge` 的宽度按单字设计（`min-width: 18px`，
 * 见 `components/css/TaskList.css`）——**其它语言的译文也必须极短**（英文取 C/H/M/L/I），
 * 否则徽章会被挤变形。完整名称在悬浮说明里给出（`TaskList.Vuln.Tip.Ranks`）。
 */
export const ACTIVE_RANK_LABELS: ReadonlyArray<{ key: keyof TaskVulnFields; i18n: string; cls: string }> = [
  { key: 'Critical', i18n: 'TaskList.Vuln.Rank.Critical', cls: 'critical' },
  { key: 'High', i18n: 'TaskList.Vuln.Rank.High', cls: 'high' },
  { key: 'Medium', i18n: 'TaskList.Vuln.Rank.Medium', cls: 'medium' },
  { key: 'Low', i18n: 'TaskList.Vuln.Rank.Low', cls: 'low' },
]

/** 信息级徽章（2026-10-28）：主机扫描端口/指纹等资产信息派生条目，单独成桶不进任何总数 */
export const INFO_STATE_LABELS: ReadonlyArray<{ key: keyof TaskVulnFields; i18n: string; cls: string }> = [
  { key: 'Info', i18n: 'TaskList.Vuln.Rank.Info', cls: 'info' },
]

/** 排除项/已闭环状态 → i18n key + 样式类（顺序即展示顺序） */
export const EXCLUDED_STATE_LABELS: ReadonlyArray<{ key: keyof TaskVulnFields; i18n: string; cls: string }> = [
  { key: 'False', i18n: 'TaskList.Vuln.State.False', cls: 'false' },
  { key: 'Ignore', i18n: 'TaskList.Vuln.State.Ignore', cls: 'ignore' },
  { key: 'Fixed', i18n: 'TaskList.Vuln.State.Fixed', cls: 'fixed' },
]

const n = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : 0)

/** 活跃漏洞总数（危+高+中+低）。误报/忽略/已修复**不计入** */
export function activeVulnTotal(task: TaskVulnFields | null | undefined): number {
  if (!task) return 0
  return n(task.Critical) + n(task.High) + n(task.Medium) + n(task.Low)
}

/** 排除项合计（误报 + 忽略）：人工排除，不算漏洞 */
export function excludedVulnTotal(task: TaskVulnFields | null | undefined): number {
  if (!task) return 0
  return n(task.False) + n(task.Ignore)
}

/**
 * 漏洞总数 = 危 + 高 + 中 + 低 + 已修复（= 总览卡片 `TotalVulns` 同式）。
 *
 * 为什么含已修复：漏洞"曾被本任务发现过"就是一次真实发现，后来修复只是状态变化；
 * 误报/忽略则属于人工排除（从来不算漏洞）。用户 2026-09-17 明确要求列表也含已修复。
 * 注意：该值可能大于四级徽章之和，差额即「已修复」徽章的数字。
 */
export function totalVulnCount(task: TaskVulnFields | null | undefined): number {
  if (!task) return 0
  return activeVulnTotal(task) + n(task.Fixed)
}

/**
 * 是否「连排除项/信息级都没有」——只有这种情况下才显示「暂无漏洞」。
 *
 * 关键：若只看活跃等级，一个"扫出 20 条但全被标为误报"的任务会显示「暂无漏洞」，
 * 用户会以为统计把那些记录漏了（结果面板里明明有一堆）。故排除项也要参与空态判定；
 * 2026-10-28 起信息级同理——主机扫描任务的端口/指纹条目是"信息"，有它们就不能算「暂无」。
 */
export function hasNoVulnAtAll(task: TaskVulnFields | null | undefined): boolean {
  if (!task) return true
  return totalVulnCount(task) === 0 && excludedVulnTotal(task) === 0 && n(task.Info) === 0
}

/** 「漏洞总数」列的悬浮说明：把构成算式写出来，方便与四级徽章/结果面板核对 */
export function vulnTotalTip(task: TaskVulnFields | null | undefined): string {
  const t = task || {}
  const parts = [
    tt('TaskList.Vuln.Tip.Total', {
      total: totalVulnCount(t),
      critical: n(t.Critical), high: n(t.High), medium: n(t.Medium), low: n(t.Low),
      fixed: n(t.Fixed),
    }),
  ]
  const excluded: string[] = []
  if (n(t.Info) > 0) excluded.push(tt('TaskList.Vuln.Tip.Item.Info', { n: n(t.Info) }))
  if (n(t.False) > 0) excluded.push(tt('TaskList.Vuln.Tip.Item.False', { n: n(t.False) }))
  if (n(t.Ignore) > 0) excluded.push(tt('TaskList.Vuln.Tip.Item.Ignore', { n: n(t.Ignore) }))
  if (excluded.length > 0) {
    parts.push(tt('TaskList.Vuln.Tip.Excluded.Total', {
      items: excluded.join(tt('TaskList.Vuln.Tip.ListSep')),
    }))
  }
  return parts.join(tt('TaskList.Vuln.Tip.PartSep'))
}

/** 漏洞统计单元格（与「漏洞总数」列）的悬浮说明：把"哪些不计入"讲清楚，数字对不上时用户能自查 */
export function vulnStateTip(task: TaskVulnFields | null | undefined): string {
  const t = task || {}
  const parts = [
    tt('TaskList.Vuln.Tip.Ranks', {
      critical: n(t.Critical), high: n(t.High), medium: n(t.Medium), low: n(t.Low),
    }),
  ]
  const excluded: string[] = []
  if (n(t.Info) > 0) excluded.push(tt('TaskList.Vuln.Tip.Item.Info', { n: n(t.Info) }))
  if (n(t.False) > 0) excluded.push(tt('TaskList.Vuln.Tip.Item.False', { n: n(t.False) }))
  if (n(t.Ignore) > 0) excluded.push(tt('TaskList.Vuln.Tip.Item.Ignore', { n: n(t.Ignore) }))
  if (n(t.Fixed) > 0) excluded.push(tt('TaskList.Vuln.Tip.Item.Fixed', { n: n(t.Fixed) }))
  if (excluded.length > 0) {
    parts.push(tt('TaskList.Vuln.Tip.Excluded.State', {
      items: excluded.join(tt('TaskList.Vuln.Tip.ListSep')),
    }))
  }
  if (n(t.Fixed) > 0) {
    parts.push(tt('TaskList.Vuln.Tip.FixedNote', { fixed: n(t.Fixed), total: totalVulnCount(t) }))
  }
  return parts.join(tt('TaskList.Vuln.Tip.PartSep'))
}

/** 需要渲染的活跃等级徽章（数量 > 0 才出现） */
export function activeRankBadges(task: TaskVulnFields | null | undefined) {
  const t = task || {}
  return ACTIVE_RANK_LABELS
    .map(({ key, i18n, cls }) => ({ key: String(key), label: tt(i18n), cls, count: n(t[key]) }))
    .filter((b) => b.count > 0)
}

/** 需要渲染的信息级徽章（数量 > 0 才出现；主机扫描端口/指纹等资产信息派生） */
export function infoStateBadges(task: TaskVulnFields | null | undefined) {
  const t = task || {}
  return INFO_STATE_LABELS
    .map(({ key, i18n, cls }) => ({ key: String(key), label: tt(i18n), cls, count: n(t[key]) }))
    .filter((b) => b.count > 0)
}

/** 需要渲染的排除项徽章（数量 > 0 才出现） */
export function excludedStateBadges(task: TaskVulnFields | null | undefined) {
  const t = task || {}
  return EXCLUDED_STATE_LABELS
    .map(({ key, i18n, cls }) => ({ key: String(key), label: tt(i18n), cls, count: n(t[key]) }))
    .filter((b) => b.count > 0)
}
