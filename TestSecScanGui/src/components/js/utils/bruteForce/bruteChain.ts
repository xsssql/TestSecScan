/**
 * bruteForce/bruteChain.ts —— 步骤链的**提取辅助**（3.506）
 *
 * 定位：链式配置里"用户怎么从响应里提取特定内容"这一环的纯逻辑层：
 *   · buildAnchorRegex —— 「选中即提取」：用户在试跑响应里选中一段值，
 *     自动生成"上下文锚定正则"（静态前缀 + 捕获组 + 静态后缀）；
 *   · extractFromResponse —— 按提取器从响应取值（与节点侧 bruteExtractFrom 同一口径：
 *     body / headers / status 三来源 + RE2 兼容正则），用于配置时的**即时预览**；
 *   · previewExtract —— 预览：返回命中区间，供响应查看器高亮"提出来的到底是哪段"。
 *
 * 正则口径：RE2 兼容子集（Go regexp 与 JS RegExp 的公共部分，禁用反向引用/lookbehind）。
 * 这里只是预览展示，判定以节点侧为准 —— 同一口径下两侧行为一致。
 */
import { responseBodyOf } from './bruteTemplate.ts'
import type { BruteExtractor } from './bruteTypes.ts'

/** 响应里的三段（提取预览按来源取文本，与节点侧同语义） */
export interface ResponseParts {
    /** 完整响应报文 */
    whole: string
    /** body（首个空行之后） */
    body: string
    /** 头（不含状态行） */
    headers: string
    /** 完整状态行（如 HTTP/1.1 200 OK） */
    statusLine: string
}

/** 从完整响应报文切出三段（头/状态行解析失败时兜底为原文） */
export function responsePartsOf(responseText: string): ResponseParts {
    const whole = String(responseText || '')
    const nlAt = whole.indexOf('\n')
    const statusLine = nlAt >= 0 ? whole.slice(0, nlAt).replace(/\r$/, '') : whole
    const headEnd = whole.indexOf('\r\n\r\n') >= 0 ? whole.indexOf('\r\n\r\n') : whole.indexOf('\n\n')
    const headers = headEnd >= 0 ? whole.slice(0, headEnd) : ''
    return { whole, body: responseBodyOf(whole), headers, statusLine }
}

/** 提取器来源 → 参与匹配的文本 */
export function sourceTextOf(parts: ResponseParts, from: BruteExtractor['from']): string {
    if (from === 'headers') return parts.headers
    if (from === 'status') return parts.statusLine
    return parts.body
}

/** 按提取器从响应取值（返回首个命中；正则非法/未命中返回空串 —— 与节点侧一致） */
export function extractFromResponse(parts: ResponseParts, ex: Pick<BruteExtractor, 'from' | 'regex' | 'group'>): string {
    const hay = sourceTextOf(parts, ex.from)
    const pattern = String(ex.regex || '').trim()
    if (!pattern) return hay.trim()
    let re: RegExp
    try {
        re = new RegExp(pattern)
    } catch {
        return ''
    }
    const m = re.exec(hay)
    if (!m) return ''
    const g = Math.trunc(ex.group) || 0
    return g > 0 && g < m.length ? (m[g] ?? '') : m[0]
}

// ───────────────────────── 选中即提取：锚定正则生成 ─────────────────────────

/** 锚点扩展时最多向两侧抓取的字符数（防止把整行都吃进锚点） */
const ANCHOR_MAX_CHARS = 24

/**
 * 判定"适合做锚点边界"的字符：分隔符/空白/常见标点。
 * 锚点停在这类字符上最稳 —— 值本身动态变化，但值前后的分隔符几乎不变。
 */
function isAnchorBoundary(ch: string): boolean {
    return /[^A-Za-z0-9_]/.test(ch)
}

/** 正则元字符转义 */
function escapeRe(s: string): string {
    return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

export interface AnchorRegexResult {
    /** 生成的正则（捕获组 1 = 选中段） */
    regex: string
    /** 捕获组下标（恒为 1；字段留给将来"整段匹配"模式） */
    group: number
    /** 左锚点（已转义，空 = 无前缀锚，直接 `^` 行首） */
    prefix: string
    /** 右锚点（已转义，空 = 无后缀锚，用行尾/贪婪兜底） */
    suffix: string
}

/**
 * 「选中即提取」：把用户在响应里选中的一段值变成提取正则。
 *
 * 策略（上下文锚定，锚点在值的**分隔符**上，值本身动态变化不影响）：
 *   · 左锚 = 边界字符（如 `=` `:` `"`) + 它前面的**连续词**（如键名 PHPSESSID）——
 *     只锚一个 `=` 在多键值对场景会错位，带上键名才稳；
 *   · 右锚 = 选中段之后最近的边界字符（`;` `"` 空格 换行…）；
 *   · 捕获组 = 选中段，生成 `prefix(.*?)suffix`；
 *   · 一侧没有边界字符（贴行首/行尾）时捕获组退化到贪婪 `[^\r\n]*`（吃到行界；
 *     3.528 前是懒惰 `*?`，无右锚时匹配空串 → 提取恒为空）。
 * 生成的正则**当场在原文上验证**（previewExtract），提不出内容时调用方提示用户手调。
 */
export function buildAnchorRegex(haystack: string, selStart: number, selEnd: number): AnchorRegexResult {
    const src = String(haystack || '')
    const n = src.length
    let start = Math.max(0, Math.min(Math.trunc(selStart), n))
    let end = Math.max(start, Math.min(Math.trunc(selEnd), n))
    // 选区两端贴着引号的取值场景（"value"）：引号归锚点，不进捕获组
    while (start < end && (src[start] === '"' || src[start] === "'")) start++
    while (end > start && (src[end - 1] === '"' || src[end - 1] === "'")) end--
    if (end <= start) return { regex: '', group: 1, prefix: '', suffix: '' }

    // 左锚：向左按「连续词 / 连续边界串」交替收集，拿到 **2 个词元**（如 `Cookie: PHPSESSID=`）
    // 或到达行界/步数上限为止。只锚单个分隔符（`=` `"`）在多键值对场景会错位；
    // 带上前面一截词元后锚点才足够独特。
    let ls = start
    let steps = 0
    let words = 0
    while (ls > 0 && steps < ANCHOR_MAX_CHARS && words < 2) {
        if (isAnchorBoundary(src[ls - 1])) {
            while (ls > 0 && isAnchorBoundary(src[ls - 1]) && steps < ANCHOR_MAX_CHARS) { ls--; steps++ }
        } else {
            while (ls > 0 && !isAnchorBoundary(src[ls - 1]) && steps < ANCHOR_MAX_CHARS) { ls--; steps++ }
            words++
        }
    }
    const prefix = src.slice(ls, start)
    // 右锚：向右吃一个**连续边界串**即止（`;` `"` 空格这类分隔符在语义上已足够）
    let re_ = end
    steps = 0
    while (re_ < n && isAnchorBoundary(src[re_]) && steps < ANCHOR_MAX_CHARS) { re_++; steps++ }
    const suffix = src.slice(end, re_)

    // 捕获组形态（3.528 修「选中即提取恒为空」）：
    //   · 两侧都有锚 → 懒惰 `(.*?)`：值夹在静态前后缀之间，最短匹配防跨键值对；
    //   · 缺一侧/两侧锚 → 贪婪 `([^\r\n]*)` 吃到行界。**不能用懒惰**——`*?` 没有右锚时
    //     匹配 0 个字符即成功，提出来的恒为空串（正则如 `center><h([^\r\n]*?)`，用户实测）。
    const group = prefix && suffix ? '(.*?)' : '([^\\r\\n]*)'
    const regex = escapeRe(prefix) + '(' + group + ')' + (suffix ? escapeRe(suffix) : '')
    return { regex, group: 1, prefix, suffix }
}

// ───────────────────────── CodeMirror ↔ 原文坐标映射（3.528） ─────────────────────────

/**
 * 原文按 `\r\n` / `\r` / `\n` 分行，与 CodeMirror 5 默认分行口径一致（行号一一对应、
 * 行内列号一致），但 CodeMirror 会把 `\r` 折叠进换行（index 偏移不含 `\r`）——
 * 直接拿 CodeMirror 的偏移当"原文偏移"用，在 CRLF 报文上每个前置换行错 1 个字符：
 * 「选中即提取」的选区因此切错位置、锚定正则随之错乱（3.526 换 CodeMirror 引入的回归）。
 * 一次扫描构建两个行首偏移表，双向换算 O(1)（配合二分 O(log n)）。
 */
export interface CmLineMaps {
    /** 原文各行的起始偏移（换行 `\r\n` 计 2、`\r`/`\n` 计 1） */
    rawStarts: number[]
    /** CodeMirror 文档各行的起始偏移（换行恒计 1） */
    cmStarts: number[]
}

export function cmLineMaps(raw: string): CmLineMaps {
    const rawStarts = [0]
    const cmStarts = [0]
    let cm = 0 // CM 视角的字符偏移：普通字符 +1，换行恒 +1（\r\n 两个原文字符只算 1 个）
    for (let i = 0; i < raw.length; i++) {
        const c = raw.charCodeAt(i)
        if (c === 13 /* \r */) {
            if (raw.charCodeAt(i + 1) === 10) { i++; cm++ }
            else cm++
        } else if (c === 10) {
            cm++
        } else {
            cm++
            continue
        }
        rawStarts.push(i + 1)
        cmStarts.push(cm)
    }
    return { rawStarts, cmStarts }
}

/** CodeMirror (line,ch) → 原文偏移（含 `\r`）；行号越界夹到首末行 */
export function rawOffsetAt(maps: CmLineMaps, line: number, ch: number): number {
    const l = Math.min(Math.max(0, Math.trunc(line)), maps.rawStarts.length - 1)
    return maps.rawStarts[l] + Math.max(0, ch)
}

/** 原文偏移（含 `\r`）→ CodeMirror index；二分定位所在行后按行内列换算 */
export function cmOffsetAt(maps: CmLineMaps, rawIdx: number): number {
    const idx = Math.max(0, Math.trunc(rawIdx))
    let lo = 0
    let hi = maps.rawStarts.length - 1
    while (lo < hi) {
        const mid = (lo + hi + 1) >> 1
        if (maps.rawStarts[mid] <= idx) lo = mid
        else hi = mid - 1
    }
    return maps.cmStarts[lo] + (idx - maps.rawStarts[lo])
}

// ───────────────────────── 预览高亮 ─────────────────────────

export interface ExtractPreview {
    /** 是否命中 */
    ok: boolean
    /** 提取到的值（捕获组） */
    value: string
    /** 命中区间（在来源文本上的 [start,end)；高亮用） */
    start: number
    end: number
    /** 正则是否非法 */
    invalid: boolean
}

/**
 * 预览：在响应上跑一遍提取器，返回命中区间（供响应查看器高亮）。
 * 取**第一个**命中（与节点侧 FindStringSubmatch 一致）。
 */
export function previewExtract(parts: ResponseParts, ex: Pick<BruteExtractor, 'from' | 'regex' | 'group'>): ExtractPreview {
    const hay = sourceTextOf(parts, ex.from)
    const pattern = String(ex.regex || '').trim()
    if (!pattern) return { ok: false, value: '', start: 0, end: 0, invalid: false }
    let re: RegExp
    try {
        re = new RegExp(pattern)
    } catch {
        return { ok: false, value: '', start: 0, end: 0, invalid: true }
    }
    const m = re.exec(hay)
    if (!m) return { ok: false, value: '', start: 0, end: 0, invalid: false }
    const g = Math.trunc(ex.group) || 0
    const value = g > 0 && g < m.length ? (m[g] ?? '') : m[0]
    const idx = m.index ?? 0
    // 区间 = 整个匹配（高亮"匹配到的整段"，捕获组是它的子集）
    return { ok: true, value, start: idx, end: idx + m[0].length, invalid: false }
}

/**
 * 从响应里**反推**提取器应绑定的来源：选中位置落在哪一段（body / headers / 状态行）。
 * 选中即提取时先定位来源，再在该段文本上生成锚定正则。
 */
export function detectSourceOf(parts: ResponseParts, absStart: number, absEnd: number): BruteExtractor['from'] {
    const headEnd = parts.whole.indexOf(parts.body && parts.body.length ? parts.body : '\u0000')
    const bodyAt = headEnd >= 0 ? headEnd : parts.whole.length
    if (absEnd <= bodyAt) {
        // 在头/状态行区域内：命中状态行（第一行）→ status，否则 headers
        const nl = parts.whole.indexOf('\n')
        const lineEnd = nl >= 0 ? nl : 0
        return absStart < lineEnd ? 'status' : 'headers'
    }
    return 'body'
}

// ───────────────────────── 相似度（3.507 结果表列） ─────────────────────────

/**
 * 「不带任何载荷」的基准请求：把模板里的 `§变量§` **全部抹空**后的报文
 *（3.507 用户口径：每行的相似度 = 渲染后的请求与"原来不带任何 payload 的请求"的相似度）。
 */
export function payloadlessTemplate(template: string): string {
    return String(template || '').replace(/§[^§\r\n]{1,200}§/g, '')
}

/**
 * 与基准请求的相似度（0~100 整数）。
 * 算法 = (公共前缀长 + 公共后缀长) / 较长者 × 100 —— O(n) 单趟扫描，
 * 对"模板 + 变量值替换"这种中段差异模式等价于精确编辑相似度，
 * 百万行结果的可见行/排序批量计算都跑得动（行 diff 那种重量级算法撑不住）。
 */
export function similarityToBase(base: string, req: string): number {
    const a = String(base || '')
    const b = String(req || '')
    if (!a.length && !b.length) return 100
    if (!a.length || !b.length) return 0
    const min = Math.min(a.length, b.length)
    let p = 0
    while (p < min && a.charCodeAt(p) === b.charCodeAt(p)) p++
    let s = 0
    while (s < min - p && a.charCodeAt(a.length - 1 - s) === b.charCodeAt(b.length - 1 - s)) s++
    return Math.round(((p + s) / Math.max(a.length, b.length)) * 100)
}
