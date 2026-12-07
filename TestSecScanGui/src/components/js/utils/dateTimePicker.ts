/**
 * dateTimePicker.ts —— 自绘日期/时间选择器的纯函数内核（2026-10-28，3.852）
 *
 * 背景：GUI 原先直接使用原生 `<input type="time">` / `<input type="date">`。
 * 原生时间控件跟随操作系统区域设置，在部分环境下强制 12 小时制并需要区分
 * 上午/下午（用户明确反馈"非常不好选择"）。为此新增自绘组件
 * `components/common/ModernDateTimePicker.vue`，GUI 内所有时间/日期选择统一走它；
 * 本文件承担其中**可单测的部分**：解析、格式化、日历矩阵、本地化标签。
 *
 * 值格式约定（必须与后端/既有数据一致，改动前先确认消费方）：
 *   - 时间：`HH:mm`（24 小时制；withSeconds 时 `HH:mm:ss`）
 *   - 日期：`YYYY-MM-DD`
 *   - 日期时间：`YYYY-MM-DDTHH:mm[:ss]`（T 分隔；消费方 brutePayload 兼容空格）
 *
 * 全部函数为纯函数（不读 DOM、不读全局状态），便于 Node 单测。
 */

export interface DateParts {
    year: number
    month: number // 1-12
    day: number   // 1-31
}

export interface TimeParts {
    hour: number   // 0-23（24 小时制，全天唯一口径）
    minute: number // 0-59
    second: number // 0-59
}

export interface DateTimeParts {
    date: DateParts
    time: TimeParts
}

/** 日历单元格（含上下月补位，固定 42 格） */
export interface DayCell {
    year: number
    month: number
    day: number
    /** 是否属于当前显示的月份 */
    current: boolean
    /** YYYY-MM-DD，便于与选中值直接比较 */
    value: string
    isToday: boolean
    selected: boolean
}

const DATE_RE = /^(\d{4})-(\d{1,2})-(\d{1,2})$/
const TIME_RE = /^(\d{1,2}):(\d{1,2})(?::(\d{1,2}))?$/
const DATETIME_RE = /^(\d{4})-(\d{1,2})-(\d{1,2})[T ](\d{1,2}):(\d{1,2})(?::(\d{1,2}))?/

export function pad2(n: number): string {
    return String(n).padStart(2, '0')
}

/** 整数钳制；非数字时返回 fallback（输入框清空、粘贴非数字等场景） */
export function clampInt(v: unknown, min: number, max: number, fallback: number): number {
    let n: number
    if (typeof v === 'number') n = v
    else if (typeof v === 'string' && v.trim() !== '') n = Number(v.trim())
    else return fallback
    if (!Number.isFinite(n)) return fallback
    const i = Math.trunc(n)
    if (i < min) return min
    if (i > max) return max
    return i
}

export function daysInMonth(year: number, month: number): number {
    // Date.UTC(y, m, 0) = 下个月第 0 天 = 本月最后一天；用 UTC 避开本地时区/DST
    return new Date(Date.UTC(year, month, 0)).getUTCDate()
}

export function isValidDateParts(p: DateParts | null | undefined): p is DateParts {
    if (!p) return false
    if (!Number.isInteger(p.year) || p.year < 1 || p.year > 9999) return false
    if (!Number.isInteger(p.month) || p.month < 1 || p.month > 12) return false
    if (!Number.isInteger(p.day) || p.day < 1) return false
    return p.day <= daysInMonth(p.year, p.month)
}

export function isValidTimeParts(p: TimeParts | null | undefined): p is TimeParts {
    if (!p) return false
    return Number.isInteger(p.hour) && p.hour >= 0 && p.hour <= 23
        && Number.isInteger(p.minute) && p.minute >= 0 && p.minute <= 59
        && Number.isInteger(p.second) && p.second >= 0 && p.second <= 59
}

export function parseDate(value: string | null | undefined): DateParts | null {
    const m = DATE_RE.exec(String(value ?? '').trim())
    if (!m) return null
    const p: DateParts = { year: Number(m[1]), month: Number(m[2]), day: Number(m[3]) }
    return isValidDateParts(p) ? p : null
}

export function parseTime(value: string | null | undefined): TimeParts | null {
    const m = TIME_RE.exec(String(value ?? '').trim())
    if (!m) return null
    const p: TimeParts = { hour: Number(m[1]), minute: Number(m[2]), second: Number(m[3] ?? 0) }
    return isValidTimeParts(p) ? p : null
}

export function parseDateTime(value: string | null | undefined): DateTimeParts | null {
    const m = DATETIME_RE.exec(String(value ?? '').trim())
    if (!m) return null
    const date: DateParts = { year: Number(m[1]), month: Number(m[2]), day: Number(m[3]) }
    const time: TimeParts = { hour: Number(m[4]), minute: Number(m[5]), second: Number(m[6] ?? 0) }
    if (!isValidDateParts(date) || !isValidTimeParts(time)) return null
    return { date, time }
}

export function formatDate(p: DateParts): string {
    return `${String(p.year).padStart(4, '0')}-${pad2(p.month)}-${pad2(p.day)}`
}

export function formatTime(p: TimeParts, withSeconds = false): string {
    return withSeconds
        ? `${pad2(p.hour)}:${pad2(p.minute)}:${pad2(p.second)}`
        : `${pad2(p.hour)}:${pad2(p.minute)}`
}

export function formatDateTime(
    date: DateParts,
    time: TimeParts,
    withSeconds = false,
    separator: 'T' | ' ' = 'T',
): string {
    return `${formatDate(date)}${separator}${formatTime(time, withSeconds)}`
}

/** 本地"今天"（用户视角的日期，不能用 UTC 的当前日） */
export function todayParts(now: Date = new Date()): DateParts {
    return { year: now.getFullYear(), month: now.getMonth() + 1, day: now.getDate() }
}

/** 本地"现在"的时刻（秒按实际值，便于时间戳类载荷精确复现） */
export function nowTimeParts(now: Date = new Date()): TimeParts {
    return { hour: now.getHours(), minute: now.getMinutes(), second: now.getSeconds() }
}

/** 月份加减（结果月份仍为 1-12） */
export function addMonths(year: number, month: number, delta: number): { year: number; month: number } {
    const idx = year * 12 + (month - 1) + delta
    return { year: Math.floor(idx / 12), month: (idx % 12 + 12) % 12 + 1 }
}

/**
 * 生成 6×7=42 格日历矩阵（固定 6 行，避免切换月份时面板高度跳动）。
 * @param weekStart 0=周日，1=周一
 */
export function buildMonthCells(
    year: number,
    month: number,
    weekStart = 1,
    selected = '',
    today: string = formatDate(todayParts()),
): DayCell[] {
    const firstWeekday = new Date(Date.UTC(year, month - 1, 1)).getUTCDay()
    const lead = (firstWeekday - weekStart + 7) % 7
    const cells: DayCell[] = []
    for (let i = 0; i < 42; i++) {
        // 先落到"本月 1 日 - lead 天"，再逐日推进；跨月由 Date.UTC 自动归一
        const d = new Date(Date.UTC(year, month - 1, 1 - lead + i))
        const y = d.getUTCFullYear()
        const m = d.getUTCMonth() + 1
        const day = d.getUTCDate()
        const value = `${String(y).padStart(4, '0')}-${pad2(m)}-${pad2(day)}`
        cells.push({
            year: y,
            month: m,
            day,
            current: y === year && m === month,
            value,
            isToday: value === today,
            selected: !!selected && value === selected,
        })
    }
    return cells
}

/**
 * i18n 语言代码 → BCP-47 标签。
 * 本项目的语言代码是 `cn` / `en` / `ja` / `zh-TW` 这类短代码，`Intl` 不认 `cn`
 * （会回退到运行环境默认语言），必须显式映射。
 */
export function localeTag(locale: string): string {
    const code = String(locale || 'cn').trim()
    const map: Record<string, string> = {
        cn: 'zh-CN',
        en: 'en-US',
        ja: 'ja-JP',
        ko: 'ko-KR',
        ru: 'ru-RU',
        de: 'de-DE',
        fr: 'fr-FR',
        es: 'es-ES',
        it: 'it-IT',
        pt: 'pt-PT',
    }
    return map[code] ?? code
}

/** 周起始日：中文/日文习惯周一，其余周日 */
export function weekStartOf(locale: string): number {
    const code = String(locale || 'cn')
    return code === 'cn' || code.startsWith('zh') || code === 'ja' ? 1 : 0
}

/** 7 个星期短名（按 weekStart 排序），Intl 生成，无需语言包键 */
export function weekdayLabels(locale: string, weekStart = weekStartOf(locale)): string[] {
    const tag = localeTag(locale)
    const out: string[] = []
    try {
        const fmt = new Intl.DateTimeFormat(tag, { weekday: 'short' })
        // 2024-01-01 是周一；按 weekStart 找到起点
        const base = Date.UTC(2024, 0, 1)
        for (let i = 0; i < 7; i++) {
            const offset = ((weekStart + i) % 7 + 7) % 7
            out.push(fmt.format(new Date(base + (offset - 1) * 86400000)))
        }
    } catch {
        out.push(...['一', '二', '三', '四', '五', '六', '日'].map((x) => '周' + x))
    }
    return out
}

/** 12 个月短名（1 月起始） */
export function monthLabels(locale: string): string[] {
    const tag = localeTag(locale)
    const out: string[] = []
    try {
        const fmt = new Intl.DateTimeFormat(tag, { month: 'short' })
        for (let m = 0; m < 12; m++) out.push(fmt.format(new Date(Date.UTC(2024, m, 1))))
    } catch {
        for (let m = 1; m <= 12; m++) out.push(`${m}月`)
    }
    return out
}

/** 年 + 月标题（如「2026年10月」/「October 2026」），Intl 生成 */
export function monthTitle(locale: string, year: number, month: number): string {
    const tag = localeTag(locale)
    try {
        return new Intl.DateTimeFormat(tag, { year: 'numeric', month: 'long' })
            .format(new Date(Date.UTC(year, month - 1, 1)))
    } catch {
        return `${year}/${pad2(month)}`
    }
}

/** 时间滚轮的可选值（24 小时制） */
export const HOUR_OPTIONS = Array.from({ length: 24 }, (_, i) => i)
export const MINUTE_OPTIONS = Array.from({ length: 60 }, (_, i) => i)
export const SECOND_OPTIONS = Array.from({ length: 60 }, (_, i) => i)
