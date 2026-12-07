/**
 * vulnListNav.ts —— 扫描结果树「上一个/下一个漏洞」的纯函数（2026-10-21）
 *
 * 用户口径：漏洞详情工具栏要能在**结果树的漏洞序列**里切换，且只刷新内容、不改当前 tab。
 * 序列口径与树一致：域名顺序 → 域名下的漏洞顺序。
 *
 * 2026-10-21 二次修正（用户明确）：切换粒度是 **URL**，不是漏洞名称——
 * 一个漏洞名称下有两个 URL 就是两个切换项，「下一个」从当前 URL 切到下一个 URL
 * （可能仍在同一个漏洞名称下）。因此导航序列见 `flattenUrlNodes`。
 *
 * 单独成模块的原因：索引差一位/选错节点不会报错，只会静默跳到别的漏洞；纯函数便于单测。
 */

import { sameUrlNode, sameVulnNode } from './vulnTreeSelection'

export interface VulnNodeRef {
  domain: string
  vuln: any
}

/** URL 级导航项：域名 → 漏洞 → URL（一个 URL = 一个切换项） */
export interface UrlNodeRef {
  domain: string
  vuln: any
  url: any
}

/**
 * 按结果树的展示顺序扁平化：域名 → 漏洞（不含 URL）。
 *
 * isVisible 可选（2026-10-21）：传入当前过滤条件下的"漏洞是否可见"判定，
 * 「上一个/下一个漏洞」只在**左侧树实际可见**的漏洞序列里切换 ——
 * 否则会跳到被状态过滤（如关闭「已修复」）隐藏的漏洞。
 */
export function flattenVulnNodes(
    scanResults: any[],
    isVisible?: (vuln: any) => boolean,
): VulnNodeRef[] {
  const out: VulnNodeRef[] = []
  for (const d of scanResults || []) {
    for (const v of d?.vulnerabilities || []) {
      if (isVisible && !isVisible(v)) continue
      out.push({ domain: String(d?.domain || ''), vuln: v })
    }
  }
  return out
}

/**
 * 按结果树顺序扁平化到 **URL 级**：域名 → 漏洞 → URL。
 *
 * 用户口径（2026-10-21）：「上一个/下一个漏洞」实际是**在上一个/下一个漏洞 URL 之间切换**；
 * 同一漏洞名称下的两个 URL 算两个切换项。传入 `urlsOfVuln` 时只纳入左侧树过滤后
 * 仍可见的 URL（与过滤条件共用同一份索引）。
 *
 * 参数名刻意不叫 visibleUrlsOf：仓库导入完整性护栏会把"与某 .ts 导出同名的裸函数调用"
 * 判成漏 import（运行期 ReferenceError），参数名与导出名重名会误报。
 */
export function flattenUrlNodes(
    scanResults: any[],
    urlsOfVuln?: (vuln: any) => any[],
): UrlNodeRef[] {
  const out: UrlNodeRef[] = []
  for (const d of scanResults || []) {
    for (const v of d?.vulnerabilities || []) {
      const urls = urlsOfVuln
          ? urlsOfVuln(v)
          : (Array.isArray(v?.urls) ? v.urls : [])
      for (const url of urls) {
        out.push({ domain: String(d?.domain || ''), vuln: v, url })
      }
    }
  }
  return out
}

/**
 * 找到当前选中 URL 在 URL 级序列中的下标。
 *
 * 匹配顺序：
 *  1. 当前选中 URL（唯一键优先；无唯一键时要求父漏洞也相同，避免同名 URL 串到别的漏洞）；
 *  2. 只有选中漏洞、没有选中 URL 时 → 该漏洞的第一条 URL；
 *  3. 都没有 → -1（调用方据此禁用/从第一条开始）。
 */
export function findUrlNodeIndex(
    list: UrlNodeRef[],
    selectedUrl: any,
    selectedVuln: any,
): number {
  if (!list.length) return -1
  if (selectedUrl) {
    const i = list.findIndex(({ vuln, url }) => {
      if (!sameUrlNode(url, selectedUrl)) return false
      // 两边都有唯一键时 sameUrlNode 已能精确区分；旧数据无键才用父漏洞兜底
      if (url?._nodeKey && selectedUrl?._nodeKey) return true
      return sameVulnNode(vuln, selectedVuln)
    })
    if (i >= 0) return i
  }
  if (selectedVuln) {
    return list.findIndex(({ vuln }) => sameVulnNode(vuln, selectedVuln))
  }
  return -1
}

/**
 * 找到当前选中漏洞在扁平序列中的下标。
 * 优先对象身份；树重建后对象变了，用 vulnHash 兜底；没有 vulnHash 的老数据用 name。
 */
export function findVulnNodeIndex(list: VulnNodeRef[], selected: any): number {
  if (!selected || !list.length) return -1
  return list.findIndex(({ vuln }) =>
    vuln === selected ||
    (!!selected.vulnHash && vuln?.vulnHash === selected.vulnHash) ||
    (!selected.vulnHash && !!selected.name && vuln?.name === selected.name))
}

/**
 * 步进漏洞索引：返回新下标；越界/空序列返回 -1（调用方据此禁用按钮）。
 * current < 0（尚未选中）时，向后一步落到第 0 条。
 */
export function stepVulnIndex(current: number, delta: number, total: number): number {
  if (total <= 0) return -1
  if (current < 0) return delta > 0 ? 0 : -1
  const next = current + delta
  return next >= 0 && next < total ? next : -1
}
