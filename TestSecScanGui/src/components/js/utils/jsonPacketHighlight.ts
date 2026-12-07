// ============================================================================
// jsonPacketHighlight.ts —— HTTP 报文 JSON 正文高亮的单遍扫描器（2026-11-05 新增）
// ============================================================================
// 背景：useHttpEditor.ts 旧实现用 5 个正则分趟打标记，有两个真实缺陷：
//   ① 数字正则 `:\s*(-?\d+…)` 会把**字符串值内部**的数字误标（"12:00:51" 里的 00/51、
//      "CVSS:3.1" 里的 3.1）→ 随后整段字符串值标记因与误标重叠被 safeAddMarker 拒绝
//      ⇒ 「2026-07-31 12:00:51」「CVSS:3.1/AV:L/…」这类值里带冒号+数字的字符串整串没有高亮；
//   ② 5 个正则全要求 `:` 前缀 ⇒ 数组裸元素（["a", 1, true, null]）完全没有高亮。
//
// 单遍扫描器替代分趟正则：
//   - 字符串**整体消费**（支持 \" 转义；未闭合时到行尾兜底）——串内任何内容都不会被误标；
//   - 读完字符串向前看非空白是否 `:` ⇒ 对象键 / 字符串值；
//   - 串外的数字 / true / false / null 直接标记——合法 JSON 里它们只出现在值位置，
//     数组裸元素自然覆盖；
//   - 产出区间互不重叠（不再依赖"重叠拒绝"兜底），键名映射沿用 useHttpEditor 既有
//     CSS 类（json-key/value/number/bool/null-highlight），界面颜色不变。
//
// 纯函数、零依赖（不 import codemirror，其依赖 navigator/document），便于 Node 单测。
// ============================================================================

export interface JsonTokenRange {
  from: number
  to: number
  cls: string
}

const JSON_WS = ' \t\r\n'
// sticky 正则：从指定下标原地匹配，避免 slice 拷贝
const NUM_RE = /-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/y
const ATOM_RE = /true|false|null/y

/**
 * 定位 HTTP 报文正文（body）起点：头与正文之间空行分隔；无空行视为整段都是正文
 * （纯 JSON 无头部、或截断报文）。与 useHttpEditor.detectContentType 的分隔符口径一致。
 */
export function findHttpBodyStart(text: string): number {
  const crlf = text.indexOf('\r\n\r\n')
  const lf = text.indexOf('\n\n')
  if (crlf >= 0 && (lf < 0 || crlf < lf)) return crlf + 4
  if (lf >= 0) return lf + 2
  return 0
}

/** 读取 text[i] 起的完整字符串字面量，返回结束下标（闭引号之后；未闭合到行尾/文末兜底，防跨串吞并） */
function readStringEnd(text: string, i: number, n: number): number {
  let j = i + 1
  while (j < n) {
    const c = text[j]
    if (c === '\\') { j += 2; continue } // 跳过转义对（\" \\ \n 等）
    if (c === '"' || c === '\n') break
    j++
  }
  if (j >= n) return n                 // 未闭合到文末
  return text[j] === '"' ? j + 1 : j   // 闭合含闭引号；遇换行截断且不含换行
}

/**
 * 从 bodyStart 起扫描 JSON 正文，产出 key / 字符串值 / 数字 / true / false / null 的标记区间。
 * 不要求文本是合法 JSON（响应可能截断/含杂讯）——扫描器对残缺输入安全降级：
 * 识别出的部分照常着色，识别不了的原文不动。
 */
export function collectJsonTokenRanges(text: string, bodyStart: number): JsonTokenRange[] {
  const out: JsonTokenRange[] = []
  const n = text.length
  let i = Math.max(0, Math.min(bodyStart, n))
  while (i < n) {
    const c = text[i]

    // ① 字符串：整体消费后向前看冒号判定 key / 字符串值
    if (c === '"') {
      const end = readStringEnd(text, i, n)
      let k = end
      while (k < n && JSON_WS.includes(text[k])) k++
      const isKey = k < n && text[k] === ':'
      out.push({ from: i, to: end, cls: isKey ? 'json-key-highlight' : 'json-value-highlight' })
      i = end
      continue
    }

    // ② 数字（串外）：合法 JSON 里只出现在值位置，数组裸元素自然覆盖
    if (c === '-' || (c >= '0' && c <= '9')) {
      NUM_RE.lastIndex = i
      const m = NUM_RE.exec(text)
      if (m && m.index === i) {
        // 词边界：`-` 必须真的引出数字（如 "--1" 的第一个 - 不匹配则原地前进）
        if (c === '-' && m[0].length < 2) { i++; continue }
        out.push({ from: i, to: i + m[0].length, cls: 'json-number-highlight' })
        i += m[0].length
        continue
      }
      i++
      continue
    }

    // ③ true / false / null（串外原子值）：加词边界防 "trueabc" 误标
    if (c === 't' || c === 'f' || c === 'n') {
      ATOM_RE.lastIndex = i
      const m = ATOM_RE.exec(text)
      if (m && m.index === i) {
        const after = text[i + m[0].length]
        const boundary = after === undefined || !(/[A-Za-z0-9_$]/.test(after))
        if (boundary) {
          const cls = m[0] === 'null' ? 'json-null-highlight'
            : (m[0] === 'true' || m[0] === 'false') ? 'json-bool-highlight' : ''
          if (cls) out.push({ from: i, to: i + m[0].length, cls })
          i += m[0].length
          continue
        }
      }
      i++
      continue
    }

    i++
  }
  return out
}
