/**
 * bruteForce/bruteDiff.ts —— 结果报文差异压缩（2026-10-05 新增）
 *
 * 背景：爆破的结果列表要能撑到百万/千万行，而**绝大多数请求包与响应包是高度相似的**
 * （同一页面只差几个数字、同一 JSON 只差一个字段）。逐行原样存 1000 万条响应不现实，
 * 因此结果只存「基线包 + 补丁」：
 *   · 与基线完全一致 → 空补丁（几字节）；
 *   · 只变了几行 → `保留N行;删除N行;新增N行+新增行文本`（十几字节）；
 *   · 差异过大（相似度低于阈值）→ 原样整包传输（并按内容哈希去重，同形状只传一次）。
 * 用户点某一行时才做「基线 + 补丁 → 完整报文」的还原（毫秒级），即"点击时立即渲染"。
 *
 * 补丁文本格式（**与 Go 侧 scanFun/HttpBruteDiff.go 逐字镜像**）：
 *   `<头部>\x1E<新增行1>\n<新增行2>…`
 *   头部 = 若干操作，用 `;` 分隔，每项：`k<行数>`（保留基线行）/ `d<行数>`（跳过基线行）/ `a<行数>`（新增 N 行）
 *   新增行文本统一放在 `\x1E` 之后，按 `\n` 分隔、按 `a` 出现的先后顺序消费。
 *   行本身不可能含 `\n`（行定义如此），因此不需要转义；`;` 只出现在头部、`\x1E` 只作分隔符。
 *   空串 = 与基线完全一致。
 *
 * 纯逻辑层（无 Vue / 无 Electron），单测见 tests/bruteStore.test.ts。
 */

/** 一段编辑操作：保留 k 行 / 删除 d 行 / 新增 a 行（新增行的文本只出现在补丁尾部） */
export interface DiffOp {
    kind: 'k' | 'd' | 'a'
    count: number
}

/** 补丁分隔符（头部与新增行文本之间） */
export const PATCH_SEP = '\x1e'

// ───────────────────────── 文本 ↔ 行 ─────────────────────────

/**
 * 文本 → 行数组。按 `\n` 切且**保留行尾的 `\r`**，
 * 这样 `lines.join('\n')` 能逐字节还原原文（HTTP 报文的 CRLF 不会被吃掉）。
 */
export function toLines(text: string): string[] {
    return String(text ?? '').split('\n')
}

/** 行数组 → 文本（toLines 的逆运算） */
export function fromLines(lines: string[]): string {
    return lines.join('\n')
}

// ───────────────────────── 差异计算（patience diff） ─────────────────────────

/**
 * 计算 base → next 的行级差异，输出**游程压缩**后的操作序列。
 * 算法：先削公共前后缀（HTTP 报文最常见的形态：头部几十行全同、只有中间几行不同），
 * 中间段用 patience（唯一行锚点）递归切分；没有锚点则整段「全删 + 全加」。
 */
export function diffLines(base: string[], next: string[]): DiffOp[] {
    const ops: DiffOp[] = []
    diffRange(base, 0, base.length, next, 0, next.length, ops)
    const merged = mergeOps(ops)
    // 归一化：全是"保留"= 两份文本逐行相同 → 返回空列表，调用方据此存**空补丁**
    // （"大部分包相同"这条路径要尽量省：空串进文本池后天然只占一份）
    return merged.every((op) => op.kind === 'k') ? [] : merged
}

function pushOp(ops: DiffOp[], kind: DiffOp['kind'], count: number): void {
    if (count > 0) ops.push({ kind, count })
}

function mergeOps(ops: DiffOp[]): DiffOp[] {
    const out: DiffOp[] = []
    for (const op of ops) {
        if (op.count <= 0) continue
        const last = out[out.length - 1]
        if (last && last.kind === op.kind) last.count += op.count
        else out.push({ kind: op.kind, count: op.count })
    }
    return out
}

function diffRange(
    a: string[], aStart: number, aEnd: number,
    b: string[], bStart: number, bEnd: number,
    out: DiffOp[],
): void {
    // 1) 公共前缀
    let prefix = 0
    while (aStart + prefix < aEnd && bStart + prefix < bEnd && a[aStart + prefix] === b[bStart + prefix]) prefix++
    if (prefix > 0) {
        pushOp(out, 'k', prefix)
        aStart += prefix
        bStart += prefix
    }

    // 2) 公共后缀（先记下来，等中间算完再补）
    let suffix = 0
    while (aEnd - suffix > aStart && bEnd - suffix > bStart && a[aEnd - suffix - 1] === b[bEnd - suffix - 1]) suffix++

    const aMidLen = aEnd - suffix - aStart
    const bMidLen = bEnd - suffix - bStart
    if (aMidLen > 0 && bMidLen > 0) {
        // 3) patience：找两侧都唯一的行作为锚点
        const anchor = findAnchor(a, aStart, aEnd - suffix, b, bStart, bEnd - suffix)
        if (anchor) {
            diffRange(a, aStart, anchor.aIndex, b, bStart, anchor.bIndex, out)
            pushOp(out, 'k', 1)
            diffRange(a, anchor.aIndex + 1, aEnd - suffix, b, anchor.bIndex + 1, bEnd - suffix, out)
        } else {
            pushOp(out, 'd', aMidLen)
            pushOp(out, 'a', bMidLen)
        }
    } else {
        pushOp(out, 'd', aMidLen)
        pushOp(out, 'a', bMidLen)
    }

    if (suffix > 0) pushOp(out, 'k', suffix)
}

/** 在 a/b 的 [start,end) 区间内找一对"两侧都只出现一次且相同"的行（取 b 中最靠前的唯一行） */
function findAnchor(
    a: string[], aStart: number, aEnd: number,
    b: string[], bStart: number, bEnd: number,
): { aIndex: number; bIndex: number } | null {
    const aCount = new Map<string, number>()
    for (let i = aStart; i < aEnd; i++) aCount.set(a[i], (aCount.get(a[i]) || 0) + 1)
    const bSeen = new Map<string, number>()
    let best: { aIndex: number; bIndex: number } | null = null
    for (let j = bStart; j < bEnd; j++) {
        const line = b[j]
        bSeen.set(line, (bSeen.get(line) || 0) + 1)
        if (aCount.get(line) !== 1) continue
        if (bSeen.get(line) !== 1) continue
        const ai = a.indexOf(line, aStart)
        if (ai >= 0 && ai < aEnd) {
            best = { aIndex: ai, bIndex: j }
            break
        }
    }
    return best
}

// ───────────────────────── 补丁编码 / 解码 / 应用 ─────────────────────────

/** 把操作序列编码成补丁文本（**与 Go 侧同格式**） */
export function encodePatch(ops: DiffOp[], next: string[]): string {
    if (ops.length === 0) return ''
    const head: string[] = []
    const added: string[] = []
    let cursor = 0
    for (const op of ops) {
        if (op.count <= 0) continue
        head.push(`${op.kind}${op.count}`)
        if (op.kind === 'k') {
            cursor += op.count          // 保留行在 next 里同样存在 → 双指针都前进
        } else if (op.kind === 'd') {
            // 删除行只存在于基线，next 里没有 → next 游标不动（写成前进会把后面的新增行取错）
        } else {
            for (let i = 0; i < op.count; i++) added.push(next[cursor + i] ?? '')
            cursor += op.count
        }
    }
    return head.join(';') + PATCH_SEP + added.join('\n')
}

export interface DecodedPatch {
    ops: DiffOp[]
    /** 新增行（按 a 操作顺序展开） */
    added: string[]
    /** 头部字符串（空 = 与基线完全一致） */
    head: string
}

/** 解码补丁文本 */
export function decodePatch(patch: string): DecodedPatch {
    const src = String(patch ?? '')
    if (!src) return { ops: [], added: [], head: '' }
    const sepAt = src.indexOf(PATCH_SEP)
    const head = sepAt === -1 ? src : src.slice(0, sepAt)
    const tail = sepAt === -1 ? '' : src.slice(sepAt + 1)
    const added = tail === '' ? [] : tail.split('\n')

    const ops: DiffOp[] = []
    if (head) {
        for (const part of head.split(';')) {
            if (!part) continue
            const kind = part[0] as DiffOp['kind']
            const count = Number(part.slice(1))
            if ((kind !== 'k' && kind !== 'd' && kind !== 'a') || !Number.isFinite(count)) continue
            ops.push({ kind, count: Math.max(0, Math.trunc(count)) })
        }
    }
    return { ops, added, head }
}

/**
 * 应用补丁：基线行 + 补丁 → 结果行。
 * 空补丁 / 无操作 → 直接返回基线（调用方通常还会用它做"完全相同"的快速判定）。
 */
export function applyPatch(base: string[], patch: string): string[] {
    const { ops, added } = decodePatch(patch)
    if (ops.length === 0) return base
    const out: string[] = []
    let cursor = 0
    let addIdx = 0
    for (const op of ops) {
        if (op.kind === 'k') {
            for (let i = 0; i < op.count; i++) out.push(base[cursor + i] ?? '')
            cursor += op.count
        } else if (op.kind === 'd') {
            cursor += op.count
        } else {
            for (let i = 0; i < op.count; i++) out.push(added[addIdx++] ?? '')
        }
    }
    return out
}

/** 应用补丁（文本入、文本出） */
export function applyPatchText(baseText: string, patch: string): string {
    if (!patch) return baseText
    return fromLines(applyPatch(toLines(baseText), patch))
}

// ───────────────────────── 编码决策 ─────────────────────────

/** 相似度阈值：保留行占比低于它就改传整包（0.4 = 变化超过 40% 就整包传） */
export const PATCH_MIN_KEEP_RATIO = 0.4

/** 单条响应允许保存的最大字符数（超出截断，界面上标注"已截断"） */
export const PACKET_KEEP_MAX = 64 * 1024

export interface EncodePacketResult {
    /** true = 整包（full 为原文）；false = 补丁（patch 为补丁文本） */
    full: boolean
    fullText: string
    patch: string
    /** 保留行占比（1 = 完全一致），用于界面/统计 */
    keepRatio: number
}

/**
 * 编码一条响应：给出基线，决定"整包"还是"补丁"。
 * @param baseText 基线包全文（首次调用传空串 → 必然整包，并由调用方登记为基线）
 */
export function encodePacket(baseText: string, currentText: string): EncodePacketResult {
    const text = currentText ?? ''
    if (!baseText) return { full: true, fullText: truncatePacket(text), patch: '', keepRatio: 0 }

    const baseLines = toLines(baseText)
    const curLines = toLines(text)
    const ops = diffLines(baseLines, curLines)
    let keep = 0
    let changed = 0
    for (const op of ops) {
        if (op.kind === 'k') keep += op.count
        else changed += op.count
    }
    const total = keep + changed
    const keepRatio = total === 0 ? 1 : keep / total
    if (keepRatio < PATCH_MIN_KEEP_RATIO) {
        return { full: true, fullText: truncatePacket(text), patch: '', keepRatio }
    }
    const patch = encodePatch(ops, curLines)
    const fullText = truncatePacket(text)
    // 单行超长（压缩过的 HTML/JSON 只有一行）时补丁≈整包：那就别用补丁，
    // 否则白白多一层还原动作，还占同样多的存储
    if (patch.length >= fullText.length) {
        return { full: true, fullText, patch: '', keepRatio }
    }
    return { full: false, fullText: '', patch, keepRatio }
}

/** 超长报文截断（保留头部；截断后的文本仍可正常做基线/补丁，只是内容不全） */
export function truncatePacket(text: string, max = PACKET_KEEP_MAX): string {
    const s = String(text ?? '')
    return s.length <= max ? s : s.slice(0, max)
}

/** 轻量内容哈希（FNV-1a 32 位，用于"同形状整包只传一次"的去重，非加密用途） */
export function quickHash(text: string): string {
    let h = 0x811c9dc5
    const s = String(text ?? '')
    for (let i = 0; i < s.length; i++) {
        h ^= s.charCodeAt(i)
        h = (h + ((h << 1) + (h << 4) + (h << 7) + (h << 8) + (h << 24))) >>> 0
    }
    return h.toString(16)
}
