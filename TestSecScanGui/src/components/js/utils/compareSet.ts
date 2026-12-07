/**
 * 文件名: compareSet.ts
 * 功能: 重放模块「对比包」的配对规则（纯函数，无 DOM / 无 Vue 依赖）
 * 说明:
 *   - 2026-10-28 起，对比序列与录制数组都按**发送实例**（pkt.sendUid）绑定，而不是
 *     IdeTraffic：用户每点一次「发送」都会生成新的 sendUid，并把这一次的请求/响应快照
 *     存进 pkt.recordings（带 uid / recorded / pktId 字段）。因此同一个数据包重发多次
 *     就是多个互相独立的实例，旧实例仍留在数组里，右键菜单只认「当前实例是否在数组内」。
 *   - 本模块只回答两个问题：
 *       · 一个 uid 对应哪个包、哪份快照（findInstanceByUid / resolveInstanceEntries）；
 *       · 当前查看的实例和谁比（compareTargetEntry：基线优先，否则相邻两两）。
 *   - 差异区间计算与高亮渲染在 packetDiff.ts / ReplayHTTP.vue 内完成。
 */

/** 数组里的一个存活条目（uid = 发送实例标识） */
export interface CompareEntry {
  uid: string
  inst: any
  pkt: any
}

/** 在所有分组里按 IdeTraffic 找数据包 */
export function findPacketById(groups: any[], id: string): any | null {
  if (!Array.isArray(groups)) return null
  for (const g of groups) {
    const list: any[] = Array.isArray(g?.packets) ? g.packets : []
    for (const p of list) {
      if (p && p.IdeTraffic === id) return p
    }
  }
  return null
}

/** 所有数据包的发送实例（pkt.recordings 里带 uid 的快照） */
export function collectInstanceEntries(groups: any[]): CompareEntry[] {
  const out: CompareEntry[] = []
  if (!Array.isArray(groups)) return out
  for (const g of groups) {
    const packets: any[] = Array.isArray(g?.packets) ? g.packets : []
    for (const p of packets) {
      const recs: any[] = Array.isArray(p?.recordings) ? p.recordings : []
      for (const r of recs) {
        if (r && typeof r === 'object' && r.uid) out.push({ uid: String(r.uid), inst: r, pkt: p })
      }
    }
  }
  return out
}

/** 按发送实例 uid 找条目（包已删除 / 快照已被淘汰时返回 null） */
export function findInstanceByUid(groups: any[], uid: string): CompareEntry | null {
  if (!uid || !Array.isArray(groups)) return null
  for (const g of groups) {
    const packets: any[] = Array.isArray(g?.packets) ? g.packets : []
    for (const p of packets) {
      const recs: any[] = Array.isArray(p?.recordings) ? p.recordings : []
      for (const r of recs) {
        if (r && r.uid === uid) return { uid, inst: r, pkt: p }
      }
    }
  }
  return null
}

/** 按加入顺序解析对比序列；包或其快照已删除的实例自动剔除 */
export function resolveInstanceEntries(uids: string[], groups: any[]): CompareEntry[] {
  const out: CompareEntry[] = []
  if (!Array.isArray(uids)) return out
  for (const uid of uids) {
    const hit: CompareEntry | null = findInstanceByUid(groups, uid)
    if (hit) out.push(hit)
  }
  return out
}

/**
 * 全局「录制包」数组：所有数据包里 recorded !== false 的发送实例，按发送时间升序。
 * 该数组跨越左侧树的所有分组（整个重放模块共享），旧快照（无 recorded 字段）按录制产物处理。
 */
export function collectRecordedEntries(groups: any[]): CompareEntry[] {
  const out: CompareEntry[] = []
  if (!Array.isArray(groups)) return out
  for (const g of groups) {
    const packets: any[] = Array.isArray(g?.packets) ? g.packets : []
    for (const p of packets) {
      const recs: any[] = Array.isArray(p?.recordings) ? p.recordings : []
      for (const r of recs) {
        if (!r || typeof r !== 'object' || !r.uid) continue
        if (r.recorded === false) continue
        out.push({ uid: String(r.uid), inst: r, pkt: p })
      }
    }
  }
  out.sort((a: CompareEntry, b: CompareEntry) => (Number(a.inst?.time) || 0) - (Number(b.inst?.time) || 0))
  return out
}

/**
 * 取「当前查看实例」在对比序列里的差异对比目标（返回 null = 无可对比对象，不高亮）。
 * baselineUid 为空、已不在序列里时，自动退回相邻两两对比（第1↔第2、第2↔第3…）。
 */
export function compareTargetEntry(
  uids: string[], groups: any[], baselineUid: string, viewedUid: string,
): CompareEntry | null {
  const entries: CompareEntry[] = resolveInstanceEntries(uids, groups)
  if (!entries.length) return null
  if (baselineUid) {
    const bp: CompareEntry | undefined = entries.find((e: CompareEntry) => e.uid === baselineUid)
    if (bp) {
      if (bp.uid === viewedUid) return null // 基线自己：所有实例都和它比，它不标
      return bp
    }
  }
  const idx: number = entries.findIndex((e: CompareEntry) => e.uid === viewedUid)
  if (idx <= 0) return null // 不在序列里，或是第一个实例（没有前一个可比）
  return entries[idx - 1]
}
