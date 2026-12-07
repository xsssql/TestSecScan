// ============================================================================
// hostProbeGenRegex.ts —— 探针实测「选中生成正则」纯函数（2026-10-31）
// ============================================================================
//
// 背景（用户反馈）：字面化正则对"内容每次会话都变"的位置不科学——比如选中 MySQL
// 握手包里的 5.7.26 生成 (5\.7\.26)，换个版本就得重建一条规则。用户的意图是
// "告诉程序这个位置存放的是动态内容"：以选中内容**前后紧邻的可打印内容为锚**，
// 把选中部分按字符构成泛化成字符类（版本正则时包捕获组提取"中间的版本号"）。
//
// 两种模式（面板模式下拉）：
//   literal —— 选区字面化（可打印 ASCII 原样/元字符转义，其余 \xHH），适合确认固定关键字；
//   anchor  —— 前锚 + 泛化字符类（+捕获组）+ 后锚，适合提取版本号等动态内容。
//
// 生成的 pattern 发给节点 compileProbeRegex（Latin-1 字节语义）匹配，均合法 RE2。
// 纯函数、无依赖，便于单测（tests/hostProbeGenMode.test.ts）。
// ============================================================================

/** 锚点提取模式：前/后锚最多取选区紧邻的连续可打印字节数 */
export const GEN_ANCHOR_MAX = 16

const META = new Set(['\\', '.', '+', '*', '?', '(', ')', '|', '[', ']', '{', '}', '^', '$'])

const isPrintable = (b: number): boolean => b >= 0x20 && b < 0x7f

/** hex 串片段（偶数长度）→ RE2 字面量：可打印 ASCII 原样（元字符转义），其余 \xHH */
export function literalizeHexSeg(seg: string): string {
  let out = ''
  for (let i = 0; i + 1 < seg.length; i += 2) {
    const b = parseInt(seg.substr(i, 2), 16)
    if (Number.isNaN(b)) continue
    const ch = String.fromCharCode(b)
    if (isPrintable(b)) out += META.has(ch) ? '\\' + ch : ch
    else out += '\\x' + b.toString(16).padStart(2, '0')
  }
  return out
}

/** 选中内容（hex 片段）→ 按字符构成推断 RE2 字符类；含不可打印/高位字节返回 null */
export function inferPrintableClass(seg: string): string | null {
  if (!seg || seg.length % 2 !== 0) return null
  let text = ''
  for (let i = 0; i < seg.length; i += 2) {
    const b = parseInt(seg.substr(i, 2), 16)
    if (Number.isNaN(b) || !isPrintable(b)) return null
    text += String.fromCharCode(b)
  }
  // 判定顺序 = 精确优先：纯数字/纯数字点/纯字母先于宽词类，避免更紧的字符类被截胡
  if (/^\d+$/.test(text)) return '\\d+'
  if (/^[0-9.]+$/.test(text)) return '[0-9.]+'
  if (/^[A-Za-z]+$/.test(text)) return '[A-Za-z]+'
  if (/^[A-Za-z0-9._-]+$/.test(text)) return '[-0-9A-Za-z._]+'
  return '[\\x20-\\x7e]+'
}

/** 锚点提取：前锚=选区前紧邻连续可打印段（≤GEN_ANCHOR_MAX，字面化），后锚同理；
 *  中间=选中内容推断的字符类，withGroup=true 时包捕获组（版本提取只捕获泛化段）。
 *  返回 null = 选中内容含不可打印字节（调用方提示改用字面模式）。
 *  例：MySQL 握手包选 "5.7.26"（前后是 0x0A/0x00 分隔符）→ "([0-9.]+)"；
 *      banner "220 vsftpd 3.0.3" 选 "3.0.3" → "220 vsftpd ([0-9.]+)"。 */
export function buildAnchorRegex(
  hex: string, byteStart: number, byteEnd: number, withGroup: boolean,
): { pattern: string; mid: string } | null {
  const from = byteStart * 2
  const to = Math.min(byteEnd + 1, hex.length / 2) * 2
  const mid = inferPrintableClass(hex.slice(from, to))
  if (!mid) return null
  const midRe = withGroup ? '(' + mid + ')' : mid
  let ps = from, n = 0
  while (ps - 2 >= 0 && n < GEN_ANCHOR_MAX) {
    const b = parseInt(hex.substr(ps - 2, 2), 16)
    if (!Number.isNaN(b) && isPrintable(b)) { ps -= 2; n++ } else break
  }
  let pe = to
  n = 0
  while (pe + 2 <= hex.length && n < GEN_ANCHOR_MAX) {
    const b = parseInt(hex.substr(pe, 2), 16)
    if (!Number.isNaN(b) && isPrintable(b)) { pe += 2; n++ } else break
  }
  const pre = literalizeHexSeg(hex.slice(ps, from))
  const post = literalizeHexSeg(hex.slice(to, pe))
  return { pattern: pre + midRe + post, mid: midRe }
}
