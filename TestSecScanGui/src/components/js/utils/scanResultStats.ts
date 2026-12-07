/**
 * scanResultStats.ts —— 「查看扫描结果」面板的漏洞统计口径（2026-09-22 新增）
 *
 * ============================================================================
 * 为什么必须收敛成纯模块（用户 2026-09-22 反馈）
 * ============================================================================
 * 同一个任务：
 *   · 任务列表徽章：危 1 / 高 538 / 中 10 / 低 7
 *   · 扫描结果面板：漏洞总数 56 / 高危 54 / 中危 2 / 低危 0
 * 「完全对不上」。根因是**面板自己按"已加载的当前页"重算**：
 *
 *     totalVulnCount = Σ(已加载行) Σ(v.urls.length)
 *
 * 而分页首屏只拉一页（`SCAN_RESULT_PAGE_SIZE`，2026-10-23 起 200 行），任务列表却是"按 `scan_vuln_result`
 * 全表 COUNT(*)" —— 两个口径在实现上就不是一回事，行数一多必然对不上。
 *
 * 控制器其实**已经**把按全量行算好的 `VulnRankStats` 一起下发（`dispatch/ScanVulnResult.go`），
 * 任务行上也有同一份（`ApplyTaskVulnRankCounts` 写入的 Critical/High/...）。
 * 本模块负责"把权威统计翻译成面板展示结构"，并在两者都拿不到时明确返回 null，
 * 让调用方**显式**退回本地累计（而不是像以前那样默默用当前页糊弄）。
 */

/** 面板展示用的漏洞统计（与控制器 config.VulnRankStats 字段一一对应） */
export interface ScanVulnStats {
  critical: number
  high: number
  medium: number
  low: number
  /** 信息级（2026-10-28）：主机扫描端口/指纹等资产信息派生条目，不计入漏洞总数 */
  info: number
  false: number
  ignore: number
  fixed: number
}

/** 本地字段名 → 控制器/任务行字段名（Go 结构体字段名，逐字镜像） */
const FIELD_MAP: ReadonlyArray<[keyof ScanVulnStats, string]> = [
  ['critical', 'Critical'],
  ['high', 'High'],
  ['medium', 'Medium'],
  ['low', 'Low'],
  ['info', 'Info'],
  ['false', 'False'],
  ['ignore', 'Ignore'],
  ['fixed', 'Fixed'],
]

function num(v: unknown): number {
  const n = Number(v)
  return Number.isFinite(n) && n > 0 ? n : 0
}

/** 是否像一份等级统计（至少带一个等级字段，避免把任意对象当统计用） */
function looksLikeStats(o: any): boolean {
  if (!o || typeof o !== 'object') return false
  return FIELD_MAP.some(([, f]) => o[f] !== undefined)
}

/**
 * 取权威统计 → 面板展示结构。
 *
 * 优先级：控制器回包的 `VulnRankStats`（刚查的，最新）> 任务列表行上的字段（同一口径）。
 * 两者都没有时返回 **null** —— 调用方据此决定是否退回本地累计（见 `statsFromLoaded`）。
 */
export function rankStatsForDisplay(controllerStats: any, taskRow: any): ScanVulnStats | null {
  const src: any = looksLikeStats(controllerStats) ? controllerStats
    : (looksLikeStats(taskRow) ? taskRow : null)
  if (!src) return null
  const out: any = {}
  for (const [k, f] of FIELD_MAP) out[k] = num(src[f])
  return out as ScanVulnStats
}

/**
 * 漏洞总数 = 危 + 高 + 中 + 低 + **已修复**（与任务列表徽章、总览卡片同式）。
 *
 * 为什么含已修复：漏洞"曾被本任务发现过"就是一次真实发现，后来修复只是状态变化；
 * **误报/忽略属人工排除项，不计入**（见 `TestSecController/config/ScanResult.go`）。
 * 信息级（info）是扫描发现的资产信息展示而非风险，同样不计入。
 */
export function totalOfStats(s: ScanVulnStats | null): number {
  if (!s) return 0
  return s.critical + s.high + s.medium + s.low + s.fixed
}

/** 排除项合计（误报 + 忽略） */
export function excludedOfStats(s: ScanVulnStats | null): number {
  if (!s) return 0
  return s.false + s.ignore
}

/**
 * **兜底**：按"已加载的漏洞明细"自算统计。
 *
 * ⚠️ 只在拿不到权威统计时使用 —— 它只覆盖**已加载的当前页**，任务行数超过一页时
 * 会小于任务列表的数字（这正是本次缺陷的成因，保留它只是为了"拿不到时别显示空白"）。
 * 入参是 `ScanResult.vue` 的 `scanResults`（域名 → 漏洞 → urls 的树）。
 */
export function statsFromLoaded(scanResults: any[]): ScanVulnStats {
  const s: ScanVulnStats = { critical: 0, high: 0, medium: 0, low: 0, info: 0, false: 0, ignore: 0, fixed: 0 }
  ;(Array.isArray(scanResults) ? scanResults : []).forEach((r: any) => {
    ;(r?.vulnerabilities || []).forEach((v: any) => {
      // 等级可能是字符串('4')或数字(4)，统一转数字比较
      const rank = v?.currentRank ?? v?.rank
      const count = v?.urls?.length || 1
      if (rank === 'false' || rank === false) s.false += count
      else if (rank === 'ignore') s.ignore += count
      else if (rank === 'fixed') s.fixed += count
      else {
        const rn = Number(rank)
        if (rn === 4) s.critical += count
        else if (rn === 3) s.high += count
        else if (rn === 2) s.medium += count
        else if (rn === 5) s.info += count
        else s.low += count
      }
    })
  })
  return s
}
