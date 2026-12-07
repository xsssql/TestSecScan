/**
 * 文件名: packetDiff.ts
 * 功能: 重放模块「自动对比」的报文差异计算（纯函数，无 DOM 依赖）
 * 说明:
 *   - 输入两份报文文本，返回**新报文**中与旧报文不同之处的字符区间；
 *   - 只做展示用高亮，不生成补丁、不改变任何报文内容；
 *   - 粒度：先按行对齐（公共前后缀 + LCS），再对改动行做字符级前后缀收敛，
 *     因此「只改了一个参数值」时只会高亮参数值本身，而不是整行/整个报文；
 *   - 换行统一归一为 LF（CodeMirror 文档本身也只存 LF），返回的 offset 可直接
 *     交给 `cm.posFromIndex()` 使用。
 *
 * 性能边界（2026-10-26）：
 *   - 超长报文不做精细 LCS（LCS 是 O(n*m) 内存），退回「公共前后缀」粗粒度；
 *   - 行数过多同样退回粗粒度；
 *   - 调用方还应在上限（DIFF_MAX_CHARS）之外直接跳过，避免在大响应上白算。
 */

export interface DiffRange {
  /** 新报文中差异片段的起始字符偏移（含） */
  start: number
  /** 新报文中差异片段的结束字符偏移（不含） */
  end: number
}

/** 建议调用方跳过的单侧文本长度上限（字符） */
export const DIFF_MAX_CHARS = 400_000

/** LCS 单元格上限（超过则不做行级 LCS，退回按位置配对） */
const MAX_LCS_CELLS = 250_000

/** 精细对比的最大行数（两侧都超过则走粗粒度前后缀） */
const MAX_DIFF_LINES = 5_000

/** 单次对比返回的区间上限（超过则合并成一个粗区间，避免 TextMarker 爆炸） */
const MAX_RANGES = 1_000

/** 统一换行：CRLF / CR → LF（CodeMirror 文档口径） */
export function normalizePacketText(text: string | null | undefined): string {
  return String(text == null ? '' : text).replace(/\r\n?/g, '\n')
}

interface LineInfo {
  text: string
  /** 行首字符偏移 */
  start: number
  /** 行尾字符偏移（不含换行符） */
  end: number
}

/** 按 LF 切行并记录每行在原字符串中的偏移 */
function splitLines(text: string): LineInfo[] {
  const lines: LineInfo[] = []
  let start = 0
  for (let i = 0; i <= text.length; i++) {
    if (i === text.length || text.charCodeAt(i) === 10) {
      lines.push({ text: text.slice(start, i), start, end: i })
      start = i + 1
    }
  }
  return lines
}

/**
 * 报文差异区间计算。
 *
 * @param oldText 上一次的报文文本
 * @param newText 本次报文文本（返回值中的 offset 均相对它）
 * @param opts.maxChars 单侧文本长度上限；超过时退回公共前后缀粗粒度
 */
export function computeDiffRanges(
  oldText: string,
  newText: string,
  opts: { maxChars?: number } = {},
): DiffRange[] {
  const oldN: string = normalizePacketText(oldText)
  const newN: string = normalizePacketText(newText)
  if (!newN || oldN === newN) return []

  const maxChars: number = opts.maxChars ?? DIFF_MAX_CHARS
  if (oldN.length > maxChars || newN.length > maxChars) {
    return clampRanges(coarseDiff(oldN, newN))
  }

  const oldLines: LineInfo[] = splitLines(oldN)
  const newLines: LineInfo[] = splitLines(newN)
  if (oldLines.length > MAX_DIFF_LINES || newLines.length > MAX_DIFF_LINES) {
    return clampRanges(coarseDiff(oldN, newN))
  }

  // 1. 先剥掉完全相同的首尾行：绝大多数重放只改中间一两行
  let prefix: number = 0
  while (
    prefix < oldLines.length &&
    prefix < newLines.length &&
    oldLines[prefix].text === newLines[prefix].text
  ) prefix++

  let suffix: number = 0
  while (
    suffix < oldLines.length - prefix &&
    suffix < newLines.length - prefix &&
    oldLines[oldLines.length - 1 - suffix].text === newLines[newLines.length - 1 - suffix].text
  ) suffix++

  const oldMid: LineInfo[] = oldLines.slice(prefix, oldLines.length - suffix)
  const newMid: LineInfo[] = newLines.slice(prefix, newLines.length - suffix)
  if (newMid.length === 0) return [] // 纯删除：新报文里没有可标记内容
  if (oldMid.length === 0) return clampRanges(markLines(newMid))

  const ranges: DiffRange[] = []
  const cells: number = oldMid.length * newMid.length
  const pairs: Array<[number, number]> =
    cells > 0 && cells <= MAX_LCS_CELLS ? lcsLinePairs(oldMid, newMid) : []

  if (pairs.length > 0) {
    // 用 LCS 的「相同行」把改动切成块；块内再按位置配对做字符级收敛。
    // 这样「中间插了几行」不会让后面的所有行都错位配成"全改"。
    let oi: number = 0
    let ni: number = 0
    for (const [mi, mj] of pairs) {
      if (mi > oi || mj > ni) {
        ranges.push(...diffBlock(oldMid.slice(oi, mi), newMid.slice(ni, mj)))
      }
      oi = mi + 1
      ni = mj + 1
    }
    if (oi < oldMid.length || ni < newMid.length) {
      ranges.push(...diffBlock(oldMid.slice(oi), newMid.slice(ni)))
    }
  } else {
    ranges.push(...diffBlock(oldMid, newMid))
  }

  return clampRanges(mergeRanges(ranges))
}

/** 公共前后缀粗粒度差异（O(n)，用于超大报文/超多行） */
function coarseDiff(oldN: string, newN: string): DiffRange[] {
  const minLen: number = Math.min(oldN.length, newN.length)
  let prefix: number = 0
  while (prefix < minLen && oldN.charCodeAt(prefix) === newN.charCodeAt(prefix)) prefix++

  let suffix: number = 0
  while (
    suffix < minLen - prefix &&
    oldN.charCodeAt(oldN.length - 1 - suffix) === newN.charCodeAt(newN.length - 1 - suffix)
  ) suffix++

  const start: number = prefix
  const end: number = newN.length - suffix
  return end > start ? [{ start, end }] : []
}

/**
 * 一个改动块：同下标行做字符级收敛，多出来的新行整行标记。
 * 旧块多出来的行是纯删除，新报文里没有对应内容，不标记。
 */
function diffBlock(oldChunk: LineInfo[], newChunk: LineInfo[]): DiffRange[] {
  if (newChunk.length === 0) return []
  if (oldChunk.length === 0) return markLines(newChunk)

  const ranges: DiffRange[] = []
  const paired: number = Math.min(oldChunk.length, newChunk.length)
  for (let i = 0; i < paired; i++) {
    ranges.push(...diffLinePair(oldChunk[i], newChunk[i]))
  }
  for (let i = paired; i < newChunk.length; i++) {
    ranges.push(...markLine(newChunk[i]))
  }
  return ranges
}

/** 行级 LCS：返回相同行的下标配对（按顺序） */
function lcsLinePairs(a: LineInfo[], b: LineInfo[]): Array<[number, number]> {
  const n: number = a.length
  const m: number = b.length
  // dp[i][j] = a[i:] 与 b[j:] 的最长公共行数
  const dp: Uint32Array = new Uint32Array((n + 1) * (m + 1))
  const width: number = m + 1
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      dp[i * width + j] = a[i].text === b[j].text
        ? dp[(i + 1) * width + (j + 1)] + 1
        : Math.max(dp[(i + 1) * width + j], dp[i * width + (j + 1)])
    }
  }

  const pairs: Array<[number, number]> = []
  let i: number = 0
  let j: number = 0
  while (i < n && j < m) {
    if (a[i].text === b[j].text) {
      pairs.push([i, j])
      i++
      j++
    } else if (dp[(i + 1) * width + j] >= dp[i * width + (j + 1)]) {
      i++
    } else {
      j++
    }
  }
  return pairs
}

/**
 * 单行对比：公共前缀 + 公共后缀收敛，中间段即差异。
 * 纯删除（旧行更长且新行被完全包含）时新报文没有可标记字符，返回空。
 */
function diffLinePair(oldLine: LineInfo, newLine: LineInfo): DiffRange[] {
  if (oldLine.text === newLine.text) return []
  const oldStr: string = oldLine.text
  const newStr: string = newLine.text
  const minLen: number = Math.min(oldStr.length, newStr.length)

  let prefix: number = 0
  while (prefix < minLen && oldStr.charCodeAt(prefix) === newStr.charCodeAt(prefix)) prefix++

  let suffix: number = 0
  while (
    suffix < minLen - prefix &&
    oldStr.charCodeAt(oldStr.length - 1 - suffix) === newStr.charCodeAt(newStr.length - 1 - suffix)
  ) suffix++

  const start: number = prefix
  const end: number = newStr.length - suffix
  if (end > start) return [{ start: newLine.start + start, end: newLine.start + end }]

  // 纯删除（旧行更长且新行被完全包含）：新报文里没有可高亮的字符
  if (oldStr.length > newStr.length) return []

  // 理论上不会走到这里（文本不同则至少有一个字符区间），兜底整行
  return markLine(newLine)
}

/** 整行标记（空行没有可标记字符，退回标记其换行符，避免零长度区间） */
function markLine(line: LineInfo): DiffRange[] {
  if (line.end > line.start) return [{ start: line.start, end: line.end }]
  return []
}

/** 批量标记整行 */
function markLines(lines: LineInfo[]): DiffRange[] {
  const ranges: DiffRange[] = []
  for (const line of lines) ranges.push(...markLine(line))
  return ranges
}

/** 排序并合并重叠/相邻区间 */
function mergeRanges(ranges: DiffRange[]): DiffRange[] {
  if (ranges.length <= 1) return ranges
  const sorted: DiffRange[] = ranges
    .filter((r) => r.end > r.start)
    .sort((a, b) => a.start - b.start || a.end - b.end)
  const merged: DiffRange[] = []
  for (const r of sorted) {
    const last: DiffRange | undefined = merged[merged.length - 1]
    if (last && r.start <= last.end) {
      if (r.end > last.end) last.end = r.end
    } else {
      merged.push({ start: r.start, end: r.end })
    }
  }
  return merged
}

/** 区间数量保护：过多时合并为一整段（宁可粗一点，也不让编辑器挂满 TextMarker） */
function clampRanges(ranges: DiffRange[]): DiffRange[] {
  const merged: DiffRange[] = mergeRanges(ranges)
  if (merged.length <= MAX_RANGES) return merged
  return [{ start: merged[0].start, end: merged[merged.length - 1].end }]
}
