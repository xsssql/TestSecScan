/**
 * @file textOperations.ts
 * @description 文本处理操作模块 - 封装所有文本处理功能（对应右键菜单操作）
 *
 * 所有函数均为纯函数或仅依赖参数，不依赖 Vue 状态，便于单元测试。
 * 对外暴露：
 *   - applyTextOperation(text, action, options)  → string
 *   - actionNames()                              → { [key]: string }  操作展示名映射（惰性求值）
 */

// ─────────────────────────────────────────────────────────────────
// 操作名称映射（供 UI 展示和日志使用）
// ─────────────────────────────────────────────────────────────────

/**
 * 操作 key → 展示名称。
 *
 * ⚠️ 必须是**函数**而不是模块级常量（2026-09-19 修复）：原先写成
 * `export const ACTION_NAMES = { …, add_prefix: tt('TextOps.AddPrefixEachLine') }`，
 * 而 `src/main.ts` 先 import `App.vue`、后 import `./i18n`，ESM 深度优先求值使本模块在
 * `setTranslator()` 注入前就求值 → `tt()` 拿到 null 翻译器 → **返回 key 本身并被永久冻结**。
 * 改为函数后与导入顺序无关，且能随语言切换重译。
 *
 * 备注：本表目前**没有调用方**（`encodingDecoding.vue` 只用到 applyTextOperation /
 * fieldDeduplicate / parseTable）。保留是为了不破坏既有导出；其中的中文字面量属历史遗留，
 * 若将来要真正展示，请一并补 i18n 键（见 CLAUDE.md 3.192 的同类问题）。
 */
import { tt } from './utils/i18nText.ts'

export function actionNames(): Record<string, string> {
    return {
    reverse_text:               '文本颠倒',
    remove_duplicate_lines:     '删除重复行',
    remove_empty_lines:         '删除空行',
    trim_lines:                 '删除首尾空格',
    remove_all_spaces:          '删除全部空格',
    delete_lines_with_selection:'删除含选中字符的行',
    keep_lines_with_selection:  '保留含选中字符的行',
    add_prefix:                 tt('TextOps.AddPrefixEachLine'),
    add_suffix:                 tt('TextOps.AddSuffixEachLine'),
    get_left_of_selection:      '取选中关键字左边(左对齐)',
    get_left_of_selection_right:'取选中关键字左边(右对齐)',
    get_right_of_selection:     '取选中关键字右边(右对齐)',
    get_right_of_selection_left:'取选中关键字右边(左对齐)',
    capitalize_first:           '首字母大写',
    lowercase_first:            '首字母小写',
    field_deduplicate:          '字段去重',
    get_current_time:           '获取当前时间',
    }
}

// ─────────────────────────────────────────────────────────────────
// 纯函数：各文本处理操作
// ─────────────────────────────────────────────────────────────────

/**
 * 文本颠倒。
 * - byLine=false：整段文本按字符整体颠倒；
 * - byLine=true：每一行分别颠倒字符，但保留原行顺序和换行。
 *
 * @param {string} text
 * @param {boolean} byLine
 * @returns {string}
 */
export function reverseText(text: string, byLine: boolean = false): string {
    if (byLine) {
        return text.split('\n').map(line => line.split('').reverse().join('')).join('\n')
    }
    return text.split('').reverse().join('')
}

/**
 * 删除重复行，保留首次出现的行，空行视为一种特殊的"重复行"也会保留首个。
 * @param {string} text
 * @returns {string}
 */
export function removeDuplicateLines(text: string): string {
    return [...new Set(text.split('\n'))].join('\n')
}

/**
 * 删除所有空行（含只含空白字符的行）。
 * @param {string} text
 * @returns {string}
 */
export function removeEmptyLines(text: string): string {
    return text.split('\n').filter(l => l.trim() !== '').join('\n')
}

/**
 * 删除每行首尾空白字符。
 * @param {string} text
 * @returns {string}
 */
export function trimLines(text: string): string {
    return text.split('\n').map(l => l.trim()).join('\n')
}

/**
 * 删除文本中的全部空白字符（含换行、制表符）。
 * @param {string} text
 * @returns {string}
 */
export function removeAllSpaces(text: string): string {
    return text.replace(/\s/g, '')
}

/**
 * 删除包含指定关键字的行。
 * @param {string} text
 * @param {string} keyword
 * @returns {string}
 */
export function deleteLinesWithKeyword(text: string, keyword: string): string {
    if (!keyword) return text
    return text.split('\n').filter(l => !l.includes(keyword)).join('\n')
}

/**
 * 只保留包含指定关键字的行。
 * @param {string} text
 * @param {string} keyword
 * @returns {string}
 */
export function keepLinesWithKeyword(text: string, keyword: string): string {
    if (!keyword) return text
    return text.split('\n').filter(l => l.includes(keyword)).join('\n')
}

/**
 * 取每行指定关键字左侧的内容（关键字从左往右数第 nth 个）。
 * 若该行不足 nth 个关键字，则整行原样输出（空行也原样保留）。
 */
export function getLeftOfKeyword(text: string, keyword: string, nth: number = 1): string {
    if (!keyword) return text
    return text.split('\n').map(l => {
        const idx = nthIndexOf(l, keyword, nth)
        return idx !== -1 ? l.substring(0, idx) : l
    }).join('\n')
}

/** 取每行关键字左侧的内容（关键字从右往左数第 nth 个） */
export function getLeftOfKeywordRight(text: string, keyword: string, nth: number = 1): string {
    if (!keyword) return text
    return text.split('\n').map(l => {
        const idx = nthLastIndexOf(l, keyword, nth)
        return idx !== -1 ? l.substring(0, idx) : l
    }).join('\n')
}

/**
 * 取每行指定关键字右侧的内容（关键字从右往左数第 nth 个）。
 * 若该行不足 nth 个关键字，则整行原样输出（空行也原样保留）。
 */
export function getRightOfKeyword(text: string, keyword: string, nth: number = 1): string {
    if (!keyword) return text
    return text.split('\n').map(l => {
        const idx = nthLastIndexOf(l, keyword, nth)
        return idx !== -1 ? l.substring(idx + keyword.length) : l
    }).join('\n')
}

/** 取每行关键字右侧的内容（关键字从左往右数第 nth 个） */
export function getRightOfKeywordLeft(text: string, keyword: string, nth: number = 1): string {
    if (!keyword) return text
    return text.split('\n').map(l => {
        const idx = nthIndexOf(l, keyword, nth)
        return idx !== -1 ? l.substring(idx + keyword.length) : l
    }).join('\n')
}

/** 查找字符串中从左往右第 n 个关键字的位置（-1 表示不存在） */
function nthIndexOf(str: string, keyword: string, nth: number): number {
    let idx = -1
    for (let i = 0; i < nth; i++) {
        idx = str.indexOf(keyword, idx + 1)
        if (idx === -1) return -1
    }
    return idx
}

/** 查找字符串中从右往左第 n 个关键字的位置（-1 表示不存在） */
function nthLastIndexOf(str: string, keyword: string, nth: number): number {
    let idx = str.length
    for (let i = 0; i < nth; i++) {
        idx = str.lastIndexOf(keyword, idx - 1)
        if (idx === -1) return -1
    }
    return idx
}

function escapeRegExp(s: string): string {
    return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

/** 解析附加框整数（1-based），非法或为空返回 null */
function parseNth(additional?: string): number | null {
    if (additional) {
        const n = parseInt(additional.trim(), 10)
        if (!isNaN(n) && n >= 1) return n
    }
    return null
}

/**
 * 智能推断「从左往右」是第几个关键字：
 *   根据选中位置（行号、列号）计算。
 */
export function inferKeywordNthFromLeft(lines: string[], line: number, ch: number, keyword: string): number {
    const currentLine = lines[line] ?? ''
    const before = currentLine.substring(0, ch)
    const matches = before.match(new RegExp(escapeRegExp(keyword), 'g'))
    return (matches ? matches.length : 0) + 1
}

/**
 * 智能推断「从右往左」是第几个关键字：
 *   根据选中位置（选中关键字之后还剩几个）计算。
 */
export function inferKeywordNthFromRight(lines: string[], line: number, ch: number, keyword: string): number {
    const currentLine = lines[line] ?? ''
    const after = currentLine.substring(ch + keyword.length)
    const matches = after.match(new RegExp(escapeRegExp(keyword), 'g'))
    return (matches ? matches.length : 0) + 1
}

/**
 * 在每行前面添加前缀字符串。
 * @param {string} text
 * @param {string} prefix
 * @returns {string}
 */
export function addPrefix(text: string, prefix: string): string {
    return text.split('\n').map(l => prefix + l).join('\n')
}

/**
 * 在每行后面追加后缀字符串。
 * @param {string} text
 * @param {string} suffix
 * @returns {string}
 */
export function addSuffix(text: string, suffix: string): string {
    return text.split('\n').map(l => l + suffix).join('\n')
}

/**
 * 每行首字母转大写（仅第一个字符）。
 * @param {string} text
 * @returns {string}
 */
export function capitalizeFirst(text: string): string {
    return text.split('\n').map(l => l.charAt(0).toUpperCase() + l.slice(1)).join('\n')
}

/**
 * 每行首字母转小写（仅第一个字符）。
 * @param {string} text
 * @returns {string}
 */
export function lowercaseFirst(text: string): string {
    return text.split('\n').map(l => l.charAt(0).toLowerCase() + l.slice(1)).join('\n')
}

/**
 * 获取当前时间的中文本地化字符串。
 * @returns {string} 如 '2024/01/01 12:00:00'
 */
export function getCurrentTime(): string {
    const now = new Date()
    const p = (n: number) => n.toString().padStart(2, '0')
    const local = `${now.getFullYear()}/${p(now.getMonth() + 1)}/${p(now.getDate())} ${p(now.getHours())}:${p(now.getMinutes())}:${p(now.getSeconds())}`
    const utc = now.toISOString()
    const gmt = now.toUTCString()
    const ts10 = Math.floor(now.getTime() / 1000).toString()
    const ts13 = now.getTime().toString()
    const ts16 = (now.getTime() * 1000).toString()      // 微秒
    const ts18 = (now.getTime() * 1000000).toString()   // 纳秒

    return [
        tt('TextOps.CurrentTime') + local,
        tt('TextOps.Ts10') + ts10,
        tt('TextOps.Ts13') + ts13,
        tt('TextOps.Ts16') + ts16,
        tt('TextOps.Ts18') + ts18,
        tt('TextOps.UtcTime') + utc,
        tt('TextOps.GmtTime') + gmt,
    ].join('\n')
}

// ─────────────────────────────────────────────────────────────────
// 字段去重（表格数据）
// ─────────────────────────────────────────────────────────────────

/**
 * @typedef {{ header: string[], lines: string[][] }} TableData
 */

/**
 * 解析带分隔符的表格文本为结构化数据。
 *
 * @param {string} text
 * @param {string} delimiter - 列分隔符
 * @returns {{ headerRow: string, headers: string[], dataRows: string[] }}
 */
export function parseTable(
    text: string,
    delimiter: string
): {
    headerRow: string,
    headers: string[],
    dataRows: string[]
} {
    const rows = text.split('\n')
    const headerRow = rows[0] ?? ''
    const headers = headerRow.split(delimiter).map(h => h.trim())
    return { headerRow, headers, dataRows: rows.slice(1) }
}

/**
 * 按指定字段对表格数据进行去重操作。
 *
 * @param {string} text       - 原始表格文本（含表头）
 * @param {string} delimiter  - 列分隔符
 * @param {string[]} fieldNames - 要去重的字段名数组
 * @returns {{ result: string, stats: { total: number, after: number, removed: number, fields: string } }}
 */
export function fieldDeduplicate(
    text: string,
    delimiter: string,
    fieldNames: string[]
): {
    result: string,
    stats: {
        total: number,
        after: number,
        removed: number,
        fields: string
    }
} {
    const { headerRow, headers, dataRows } = parseTable(text, delimiter)

    // 找出字段在表头中的列索引
    const indexes: number[] = []
    const notFound: string[] = []

    for (const name of fieldNames) {
        const idx = headers.indexOf(name.trim())
        if (idx !== -1) indexes.push(idx)
        else notFound.push(name.trim())
    }

    if (indexes.length === 0) {
        throw new Error(`所有字段均未找到。未找到: ${notFound.join(', ')}。可用字段: ${headers.join(', ')}`)
    }

    if (notFound.length > 0) {
        console.warn(`[TextOps] 字段去重：以下字段未找到并已跳过: ${notFound.join(', ')}`)
    }

    const fieldInfo: string = indexes
        .map(i => `"${headers[i]}"(第${i + 1}列)`)
        .join(', ')

    const seen = new Set<string>()
    const deduped: string[] = [headerRow]

    let removedCount = 0

    for (const row of dataRows) {
        if (!row.trim()) continue

        const cols = row.split(delimiter).map(c => c.trim())

        const key = indexes
            .map(i => cols[i] ?? '')
            .join('\0')  // 使用 \0 作为安全分隔符

        if (!seen.has(key)) {
            seen.add(key)
            deduped.push(row)
        } else {
            removedCount++
        }
    }

    const stats = {
        total: dataRows.filter(r => r.trim()).length,
        after: deduped.length - 1,
        removed: removedCount,
        fields: fieldInfo,
    }

    return {
        result: deduped.join('\n'),
        stats
    }
}

// ─────────────────────────────────────────────────────────────────
// 统一分发入口
// ─────────────────────────────────────────────────────────────────

/**
 * 根据 action 名称对文本执行对应的处理操作。
 * 需要额外参数（keyword/prefix 等）的操作通过 options 传入。
 *
 * @param {string} text    - 要处理的原始文本
 * @param {string} action  - 操作名称（与 ACTION_NAMES 的 key 对应）
 * @param {object} [options]
 * @param {string} [options.keyword]     - 选中的关键字（用于行过滤/取值操作）
 * @param {string} [options.additional]  - 附加框的值（用于前缀/后缀/分隔符）
 * @returns {{ result: string, extra?: any }} result 为处理后文本，extra 为附加信息（如去重统计）
 * @throws {Error} 不支持的操作 / 缺少必要参数
 */
export function applyTextOperation(
    text: string,
    action: string,
    options: {
        keyword?: string
        additional?: string
        cursorLine?: number
        cursorCh?: number
        byLine?: boolean
    } = {}
): { result: string, extra?: any } {

    const { keyword = '', additional = '', cursorLine = -1, cursorCh = -1, byLine = false } = options

    switch (action) {
        case 'reverse_text':
            return { result: reverseText(text, byLine) }

        case 'get_current_time':
            return { result: getCurrentTime() }

        case 'remove_duplicate_lines':
            return { result: removeDuplicateLines(text) }

        case 'remove_empty_lines':
            return { result: removeEmptyLines(text) }

        case 'trim_lines':
            return { result: trimLines(text) }

        case 'remove_all_spaces':
            return { result: removeAllSpaces(text) }

        case 'delete_lines_with_selection':
            if (!keyword) throw new Error(tt('TextOps.Alert.SelectKeywordFirst'))
            return { result: deleteLinesWithKeyword(text, keyword) }

        case 'keep_lines_with_selection':
            if (!keyword) throw new Error(tt('TextOps.Alert.SelectKeywordFirst'))
            return { result: keepLinesWithKeyword(text, keyword) }

        case 'get_left_of_selection':
            if (!keyword) throw new Error(tt('TextOps.Alert.SelectKeywordFirst'))
            return {
                result: getLeftOfKeyword(
                    text,
                    keyword,
                    parseNth(additional) ?? inferKeywordNthFromLeft(text.split('\n'), cursorLine, cursorCh, keyword)
                )
            }

        case 'get_left_of_selection_right':
            if (!keyword) throw new Error(tt('TextOps.Alert.SelectKeywordFirst'))
            return {
                result: getLeftOfKeywordRight(
                    text,
                    keyword,
                    parseNth(additional) ?? inferKeywordNthFromRight(text.split('\n'), cursorLine, cursorCh, keyword)
                )
            }

        case 'get_right_of_selection':
            if (!keyword) throw new Error(tt('TextOps.Alert.SelectKeywordFirst'))
            return {
                result: getRightOfKeyword(
                    text,
                    keyword,
                    parseNth(additional) ?? inferKeywordNthFromRight(text.split('\n'), cursorLine, cursorCh, keyword)
                )
            }

        case 'get_right_of_selection_left':
            if (!keyword) throw new Error(tt('TextOps.Alert.SelectKeywordFirst'))
            return {
                result: getRightOfKeywordLeft(
                    text,
                    keyword,
                    parseNth(additional) ?? inferKeywordNthFromLeft(text.split('\n'), cursorLine, cursorCh, keyword)
                )
            }

        case 'add_prefix':
            if (!additional) throw new Error(tt('TextOps.Alert.NeedPrefix'))
            return { result: addPrefix(text, additional) }

        case 'add_suffix':
            if (!additional) throw new Error(tt('TextOps.Alert.NeedSuffix'))
            return { result: addSuffix(text, additional) }

        case 'capitalize_first':
            return { result: capitalizeFirst(text) }

        case 'lowercase_first':
            return { result: lowercaseFirst(text) }

        case 'to_pinyin':
            throw new Error(tt('TextOps.Alert.PinyinUnsupported'))

        default:
            throw new Error(`未知操作: ${action}`)
    }
}
