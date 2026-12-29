/**
 * scanTreeFilter.ts —— 扫描结果左侧树「状态过滤」纯逻辑（2026-10-21）
 *
 * ============================================================================
 * 为什么必须按 URL 过滤，而不是按漏洞节点过滤
 * ============================================================================
 * 左侧树是 **域名 → 漏洞 → URL** 三级，但状态（危/高/中/低/误报/忽略/已修复）
 * 是 **URL 级**的：`scan_vuln_result` 每行 = 一条漏洞明细实例（一个 URL），
 * 重扫未命中的单条 URL 会被标记为 fixed，同一漏洞下其它 URL 仍可能是 4/3/2/1。
 *
 * 旧实现只比较**漏洞节点**的 `currentRank`（实际是第一条明细实例的状态）：
 * 一个「POC扫描 + 已修复」多标签 URL 只要挂在一条仍为危/高/中/低的漏洞节点下，
 * 关闭「已修复」过滤后依然会显示 —— 用户报障的正是这个现象。
 *
 * 本模块按 **每个 URL 自己的 currentRank/rank** 建立可见性索引：
 *   - URL 自己带状态 → 用它；
 *   - 旧数据没有 URL 级状态 → 退回所属漏洞的状态（保持兼容）。
 * 漏洞节点只要还有至少一个可见 URL 就保留；全部被过滤则整节点（及空域名）隐藏。
 *
 * 纯函数 + 单测（tests/scanTreeFilter.test.ts），组件只负责渲染索引结果。
 */

// 标签过滤需要的历史中文值归一（与树上来源胶囊/AI验证标签同一套别名表，避免两处各写一套）
import { normSourceTag } from './vulnMetaLabels'
import { normAiVerifyTag } from './aiVerifyTag'

/** FilterBar 的 value → 数据里的 rank 值（等级用数字字符串，状态用同名字符串） */
export const LEVEL_FILTER_VALUE: Record<string, string> = {
  critical: '4',
  high: '3',
  medium: '2',
  low: '1',
  info: '5', // 信息级（2026-10-28）：主机扫描端口/指纹等资产信息派生条目
}

/** 归一化单个对象的 rank 值（兼容数字 4 / 字符串 '4' / 历史中文「已修复」） */
export function normRankValue(obj: any): string {
  const raw = obj?.currentRank ?? obj?.rank
  return String(raw ?? '').trim().toLowerCase()
}

/**
 * URL 的过滤状态值。
 *
 * 口径：URL 自己的 currentRank/rank 优先；为空时退回所属漏洞节点的状态
 * （历史数据/某些链路只给了漏洞级状态，不能因此把整条 URL 漏掉）。
 */
export function urlStatusRank(urlData: any, vuln?: any): string {
  const own = normRankValue(urlData)
  return own || normRankValue(vuln)
}

/** activeFilters（FilterBar value）→ 可直接与 rank 比对的集合。空数组表示不过滤。 */
export function filterRankSet(activeFilters: string[]): Set<string> {
  const set = new Set<string>()
  for (const f of activeFilters || []) {
    set.add(LEVEL_FILTER_VALUE[f] !== undefined ? LEVEL_FILTER_VALUE[f] : f)
  }
  return set
}

// ============================================================================
// 标签过滤（2026-11-12，用户需求：右键「过滤 → 标签过滤」多选）
// ============================================================================
// 标签来自 URL/漏洞节点上的三类字段（与树上的来源胶囊/扫描类型/版本匹配徽标同一口径）：
//   - sourceTag：poc / ai-pentest（AI自动渗透）/ ai-audit（AI代码审计=代码审计）/ sca（SCA组件扫描）
//     ——历史落库的中文值经 normSourceTag 归一（与来源胶囊同一套别名表）；
//   - aiVerifyTag：ai-confirmed（AI实测POC成功）/ ai-false / ai-failed（经 normAiVerifyTag 归一）；
//   - scanKind：web（Web扫描）/ host（主机扫描）；cveLibMatch：版本匹配（CVE 漏洞库命中）。

/** 标签过滤的全部可选键（顺序即右键菜单显示顺序；全勾 = 不过滤） */
export const TAG_FILTER_KEYS: string[] = [
  'ai-pentest',   // AI自动渗透（SourceTag）
  'ai-confirmed', // AI验证成功（AiVerifyTag）
  'ai-false',     // AI验证误报（AiVerifyTag）
  'cvelib',       // 版本匹配（CVE 漏洞库命中）
  'web',          // Web扫描（scanKind）
  'host',         // 主机扫描（scanKind）
  'sca',          // SCA组件扫描（SourceTag）
  'ai-audit',     // 代码审计（AI代码审计POC，SourceTag）
]

/** 收集单个 URL（回退漏洞级字段）身上命中的全部标签键 */
export function urlTagSet(urlData: any, vuln?: any): Set<string> {
  const tags = new Set<string>()
  const src = normSourceTag(urlData?.sourceTag || vuln?.sourceTag)
  if (src) tags.add(src)
  const av = normAiVerifyTag(urlData?.aiVerifyTag || vuln?.aiVerifyTag)
  if (av) tags.add(av)
  const kind = String(urlData?.scanKind || vuln?.scanKind || '').trim().toLowerCase()
  // 来源为 AI / SCA 的条目不再叠加 web/host 扫描类型标签：
  // 否则“只看 AI 自动渗透”（取消勾选 Web 扫描）会把 AI 条目也一起隐藏。
  // 普通 POC 扫描（sourceTag 为空或 poc）仍按 web/host 归类。
  if ((!src || src === 'poc') && (kind === 'web' || kind === 'host')) tags.add(kind)
  if (urlData?.cveLibMatch ?? vuln?.cveLibMatch) tags.add('cvelib')
  return tags
}

/** 树过滤索引：原漏洞对象 → 可见 URL 列表（保持对象身份，不影响右键改等级等既有逻辑） */
export interface ScanTreeFilterIndex {
  /** 漏洞节点 → 过滤后仍可见的 URL（顺序与原数组一致） */
  visibleUrlsByVuln: Map<any, any[]>
  /** 域名 → 可见 URL 总数（域名节点徽标用） */
  countByDomain: Map<string, number>
}

/**
 * 构建过滤索引。
 *
 * activeFilters 为空 = 用户清空了全部等级条件 → 等级不设限（与旧行为一致：
 * 清除过滤应显示所有结果，包括误报/忽略）。
 * tagFilters 语义（2026-12-22 修复）：勾选 = 允许带该标签的条目；**取消勾选 = 排除带该标签的条目**。
 *   条目只要命中任意一个未勾选标签就隐藏——修复“取消勾选 版本匹配 后，同时带 web/poc 标签的
 *   版本匹配条目仍显示”的问题。
 *   - tagFilters 为空数组 = 一个标签都没勾 → 没有任何条目可见（严格语义，保持既有行为）；
 *   - 勾满全部 TAG_FILTER_KEYS = 不过滤；
 *   - 未带任何标签的旧数据在部分勾选时不会被误隐藏（无未勾选标签命中）。
 * 两者同时给出时取**交集**：URL 必须等级在勾选集合内 **且** 不带任何未勾选标签。
 */
export function buildScanTreeFilterIndex(
    scanResults: any[],
    activeFilters: string[],
    tagFilters?: string[],
): ScanTreeFilterIndex {
  const visibleUrlsByVuln = new Map<any, any[]>()
  const countByDomain = new Map<string, number>()
  const allowed = (activeFilters || []).length > 0 ? filterRankSet(activeFilters) : null
  const tagFilter = (() => {
    if (tagFilters === undefined) return null // 调用方未启用标签过滤（旧调用/单测兼容：不设限）
    const arr = tagFilters.filter(Boolean)
    if (arr.length === 0) return { allowNone: true, unchecked: new Set<string>() } // 全不勾 = 无条目可见
    const checked = new Set(arr)
    const unchecked = new Set<string>()
    for (const k of TAG_FILTER_KEYS) {
      if (!checked.has(k)) unchecked.add(k)
    }
    if (unchecked.size === 0) return null // 全勾 = 不过滤
    return { allowNone: false, unchecked }
  })()

  for (const domainNode of Array.isArray(scanResults) ? scanResults : []) {
    let domainCount = 0
    for (const vuln of (domainNode?.vulnerabilities || [])) {
      const urls = Array.isArray(vuln?.urls) ? vuln.urls : []
      const visible = urls.filter((urlData: any) => {
        if (allowed && !allowed.has(urlStatusRank(urlData, vuln))) return false
        if (tagFilter) {
          if (tagFilter.allowNone) return false
          const tags = urlTagSet(urlData, vuln)
          for (const t of tags) {
            if (tagFilter.unchecked.has(t)) return false
          }
        }
        return true
      })
      if (visible.length > 0) {
        visibleUrlsByVuln.set(vuln, visible)
        domainCount += visible.length
      }
    }
    if (domainCount > 0) {
      countByDomain.set(String(domainNode?.domain ?? ''), domainCount)
    }
  }

  return { visibleUrlsByVuln, countByDomain }
}

/** 漏洞节点过滤后是否还可见（至少一个 URL 命中当前过滤条件） */
export function isVulnVisible(index: ScanTreeFilterIndex, vuln: any): boolean {
  return index.visibleUrlsByVuln.has(vuln)
}

/** 漏洞节点过滤后的 URL 列表（无可见 URL 时返回空数组） */
export function visibleUrlsOf(index: ScanTreeFilterIndex, vuln: any): any[] {
  return index.visibleUrlsByVuln.get(vuln) || []
}

/** 漏洞节点过滤后的 URL 数量（树节点右侧计数用） */
export function visibleUrlCount(index: ScanTreeFilterIndex, vuln: any): number {
  const urls = index.visibleUrlsByVuln.get(vuln)
  return urls ? urls.length : 0
}

// ============================================================================
// 左侧树节点图标类型（2026-12-22，用户需求）
// ============================================================================
// 漏洞节点图标不再只看等级，而是按“发现来源/类型”区分：
//   - ai     ：AI 渗透代理 / MCP 上报（SourceTag=ai-pentest/ai-audit，或 VulnHash 以 ai- 开头）
//   - cvelib ：版本匹配（VulnID=vuln-cvelib，cveLibMatch=true）
//   - host   ：主机扫描（scanKind=host；主机组件聚合节点 isComponent）
//   - poc    ：POC 扫描（其余普通扫描结果）
// 等级仍由节点左侧色条与图标底色表达（.icon-critical/.icon-high/...），两者互不冲突。

export type SourceIconKind = 'ai' | 'poc' | 'cvelib' | 'host'

const AI_SOURCE_CODES = new Set(['ai-pentest', 'ai-audit'])

function isAiVulnHash(v: any): boolean {
  return String(v?.vulnHash || v?.VulnHash || '').startsWith('ai-')
}

/** 单个 URL 节点的图标类型（URL 自身字段优先，回退所属漏洞节点） */
export function urlSourceIconKind(urlData: any, vuln?: any): SourceIconKind {
  const src = normSourceTag(urlData?.sourceTag || vuln?.sourceTag)
  if (AI_SOURCE_CODES.has(src)) return 'ai'
  if (isAiVulnHash(urlData) || isAiVulnHash(vuln)) return 'ai'
  if (urlData?.cveLibMatch ?? vuln?.cveLibMatch) return 'cvelib'
  const kind = String(urlData?.scanKind || vuln?.scanKind || '').trim().toLowerCase()
  if (kind === 'host') return 'host'
  return 'poc'
}

/** 漏洞节点的图标类型（聚合节点：任一 URL 为 AI 则 AI 优先；组件聚合节点 = 主机扫描） */
export function vulnSourceIconKind(vuln: any): SourceIconKind {
  const urls = Array.isArray(vuln?.urls) ? vuln.urls : []
  const srcs = [vuln?.sourceTag, ...urls.map((u: any) => u?.sourceTag)]
      .map((s: any) => normSourceTag(s))
      .filter(Boolean)
  if (srcs.some((s: string) => AI_SOURCE_CODES.has(s))) return 'ai'
  if (isAiVulnHash(vuln) || urls.some((u: any) => isAiVulnHash(u))) return 'ai'
  if (vuln?.isComponent) return 'host'
  if (vuln?.cveLibMatch || urls.some((u: any) => u?.cveLibMatch)) return 'cvelib'
  const kind = String(vuln?.scanKind || '').trim().toLowerCase()
  if (kind === 'host' || urls.some((u: any) => String(u?.scanKind || '').trim().toLowerCase() === 'host')) return 'host'
  return 'poc'
}
