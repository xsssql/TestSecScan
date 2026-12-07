/**
 * 扫描结果左侧树的选中态判定（2026-10-21 重构）
 *
 * 用户口径：
 *  - "用户点击哪个漏洞，只显示那个的选中效果"；
 *  - "不要选中上级父节点"；
 *  - "存在两个漏洞 URL 地址一样时，不要两个都看起来被选中"。
 *
 * 旧实现的两个问题：
 *  1. URL 选中只比较 `cur.url === urlData.url` ⇒ 同一漏洞下两条相同 URL 会同时高亮；
 *  2. 点 URL 会把 `selectedVulnerability` 指到父漏洞，父漏洞节点也套上 `vuln-node-active`。
 *
 * 新口径：
 *  - 每个树节点带唯一 `_nodeKey`（ScanResult.vue 建树时生成），选中优先按 `_nodeKey` 比较；
 *  - 选中分两种 kind：'vuln' = 点的漏洞节点，'url' = 点的 URL 节点，只有对应 kind 才高亮；
 *  - 没有 `_nodeKey` 的旧数据退回"URL + 父漏洞"双条件，仍能避免跨漏洞串高亮。
 */

export type TreeSelectionKind = 'vuln' | 'url'

/** 是否同一个漏洞树节点：唯一键 > vulnHash > 名称（旧数据兜底） */
export function sameVulnNode(a: any, b: any): boolean {
  if (!a || !b) return false
  if (a === b) return true
  if (a._nodeKey && b._nodeKey && a._nodeKey === b._nodeKey) return true
  // 唯一键不同不代表不是同一个漏洞：树重建/分页顺序变化会重算键，
  // 此时用语言无关的 vulnHash 兜底；两者都有键但键不同且无 hash ⇒ 明确不是同一个。
  if (a.vulnHash && b.vulnHash) return a.vulnHash === b.vulnHash
  if (a._nodeKey && b._nodeKey) return false
  return !!a.name && a.name === b.name
}

/** 是否同一条 URL 树节点：唯一键优先；没有唯一键才退回 URL 文本（旧数据） */
export function sameUrlNode(a: any, b: any): boolean {
  if (!a || !b) return false
  if (a === b) return true
  if (a._nodeKey && b._nodeKey) return a._nodeKey === b._nodeKey
  const ua = String(a.url || '')
  return ua !== '' && ua === String(b.url || '')
}

/** 漏洞节点是否高亮：只有"点的是漏洞节点"时才高亮，点 URL 不连带父节点 */
export function isVulnNodeActive(
    vuln: any,
    selectedVuln: any,
    kind: TreeSelectionKind | string,
): boolean {
  return kind === 'vuln' && sameVulnNode(vuln, selectedVuln)
}

/**
 * URL 节点是否高亮：只有"点的是 URL 节点"时才高亮。
 *
 * 有 `_nodeKey` 时只比唯一键 —— 即使两条 URL 文本完全一样，也只有被点的那条高亮。
 * 旧数据没有唯一键时，额外要求父漏洞一致，避免同名/同 URL 的其它漏洞跟着高亮。
 */
export function isUrlNodeActive(
    urlData: any,
    vuln: any,
    selectedUrl: any,
    selectedVuln: any,
    kind: TreeSelectionKind | string,
): boolean {
  if (kind !== 'url') return false
  if (!sameUrlNode(urlData, selectedUrl)) return false
  if (urlData?._nodeKey && selectedUrl?._nodeKey) return true
  return sameVulnNode(vuln, selectedVuln)
}
