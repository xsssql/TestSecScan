/**
 * virtualList.ts —— 审计结果树「虚拟滚动」纯逻辑（2026-09-14）
 *
 * 背景：代码审计结果树是"漏洞 → 文件"两级结构，用户点「查看更多」可累计加载上千条，
 * 全部展开后 DOM 行数上万 → 面板滚动卡顿。本模块把树**扁平化成可见行数组**并按
 * 滚动位置算出只渲染的窗口，组件侧只负责渲染窗口内的行。
 *
 * 拆成纯函数的目的：窗口计算的边界（列表为空、滚动越界、视口未测量、超采样收敛）
 * 最容易出错，用 node:test 直接覆盖比在组件里靠肉眼验证可靠。
 */

/** 单行高度（px）：必须与 CSS 中虚拟行的固定高度一致，否则滚动条长度与实际内容错位。 */
export const TREE_ROW_H = 28

/** 超采样行数：窗口上下各多渲染几行，缓解快速滚动时的白屏。 */
export const TREE_OVERSCAN = 6

/** 扁平化后的树行：漏洞层（vuln）或文件层（file）。 */
export interface TreeRow {
  kind: 'vuln' | 'file'
  /** 稳定 key（漏洞用 vuln.key，文件用 vuln.key + ':' + path） */
  key: string
  /** 所属漏洞节点（文件行也带，便于取规则名/等级） */
  vuln: any
  /** 仅文件行有值 */
  file?: any
}

/**
 * flattenAuditTree 把"漏洞 → 文件"两级树按**当前展开状态**扁平化成行数组。
 * rootOpen=false（根节点收起）时返回空数组——与界面表现一致。
 * 入参为任意结构的树数组（组件传 vulnTree），保持 any 以避免与组件类型耦合。
 */
export function flattenAuditTree(vulnTree: any[], rootOpen = true): TreeRow[] {
  if (!rootOpen || !Array.isArray(vulnTree) || vulnTree.length === 0) return []
  const rows: TreeRow[] = []
  for (const vuln of vulnTree) {
    if (!vuln) continue
    rows.push({ kind: 'vuln', key: String(vuln.key ?? rows.length), vuln })
    if (!vuln.open) continue
    const files = Array.isArray(vuln.files) ? vuln.files : []
    for (const file of files) {
      rows.push({ kind: 'file', key: String(vuln.key ?? '') + ':' + String(file?.path ?? ''), vuln, file })
    }
  }
  return rows
}

/** 虚拟窗口：start/end 为渲染区间（左闭右开），offsetTop 为窗口顶部相对列表顶部的偏移。 */
export interface VirtualWindow {
  start: number
  end: number
  offsetTop: number
  totalHeight: number
}

/**
 * computeVirtualWindow 由滚动位置算出渲染窗口。
 * 边界口径（均有单测守）：
 *   - total<=0 → 空窗口（totalHeight=0），避免渲染出负高度垫片；
 *   - viewportH<=0（尚未测量到容器高度，如首帧）→ **全量渲染**：
 *     宁可渲染多一点，也不能因为"视口未知"而算成空窗口导致整棵树消失；
 *   - scrollTop 越界（程序化滚动/列表变短）→ 夹到 [0, maxTop]；
 *   - 超采样后仍夹在 [0, total]，end 至少为 start+1（保证滚动到底部时最后一行可见）。
 */
export function computeVirtualWindow(
  total: number,
  scrollTop: number,
  viewportH: number,
  rowH: number = TREE_ROW_H,
  overscan: number = TREE_OVERSCAN,
): VirtualWindow {
  if (!Number.isFinite(total) || total <= 0) {
    return { start: 0, end: 0, offsetTop: 0, totalHeight: 0 }
  }
  const h = rowH > 0 ? rowH : TREE_ROW_H
  const totalHeight = total * h
  if (!Number.isFinite(viewportH) || viewportH <= 0) {
    return { start: 0, end: total, offsetTop: 0, totalHeight }
  }
  const maxTop = Math.max(0, totalHeight - viewportH)
  const top = Math.min(Math.max(0, Number.isFinite(scrollTop) ? scrollTop : 0), maxTop)
  const first = Math.floor(top / h)
  const visible = Math.ceil(viewportH / h)
  let start = first - overscan
  if (start < 0) start = 0
  let end = first + visible + overscan
  if (end > total) end = total
  if (end <= start) end = Math.min(total, start + 1)
  return { start, end, offsetTop: start * h, totalHeight }
}
