/**
 * bruteForce/brutePayload.ts —— 载荷生成 + payload 处理链（2026-10-05 新增）
 *
 * 纯逻辑层（无 Vue / 无 Electron），单测见 tests/bruteForce.test.ts。
 *
 * 两条链路刻意分开，便于 UI 展示"原始值 → 处理后值"：
 *   generateFromSource()  载荷源 → 原始 payload 数组（可缓存）
 *   applyProcessors()     单个 payload → 依次经过处理链（前缀/后缀/替换/编码/hash/JS…）→ 最终值
 */
import {
    MAX_TEXT_PAYLOADS,
    MAX_GENERATED_PAYLOADS,
    type PayloadSource,
    type PayloadProcessor,
    type Rng,
    EMPTY_PAYLOAD,
} from './bruteTypes.ts'
import { compactHashHex, shaHexViaSubtle, strToUtf8Bytes } from './bruteCrypto.ts'
import { splitSharedLine } from './bruteTemplate.ts'

// ───────────────────────── 通用小工具 ─────────────────────────

/** 文本 → 行数组（兼容 \r\n；末尾换行不算一行；中间空行保留，便于做"空 payload"字典） */
export function splitLines(text: string): string[] {
    if (!text) return []
    const lines = String(text).replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n')
    while (lines.length > 0 && lines[lines.length - 1] === '') lines.pop()
    return lines
}

/** 字节 → base64（不依赖 btoa，Node 单测同样可用） */
export function bytesToBase64(bytes: Uint8Array): string {
    const chars = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/'
    let out = ''
    let i = 0
    for (; i + 2 < bytes.length; i += 3) {
        const n = (bytes[i] << 16) | (bytes[i + 1] << 8) | bytes[i + 2]
        out += chars[(n >> 18) & 63] + chars[(n >> 12) & 63] + chars[(n >> 6) & 63] + chars[n & 63]
    }
    const rest = bytes.length - i
    if (rest === 1) {
        const n = bytes[i] << 16
        out += chars[(n >> 18) & 63] + chars[(n >> 12) & 63] + '=='
    } else if (rest === 2) {
        const n = (bytes[i] << 16) | (bytes[i + 1] << 8)
        out += chars[(n >> 18) & 63] + chars[(n >> 12) & 63] + chars[(n >> 6) & 63] + '='
    }
    return out
}

/** HTML 实体转义 */
export function escapeHtmlText(s: string): string {
    return String(s)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;')
}

/** 十六进制（UTF-8 字节） */
export function toHexText(s: string): string {
    const bytes = strToUtf8Bytes(String(s))
    let out = ''
    for (let i = 0; i < bytes.length; i++) out += bytes[i].toString(16).padStart(2, '0')
    return out
}

/** 数值左侧补零 */
export function padNumber(value: number, width: number): string {
    const sign = value < 0 ? '-' : ''
    const abs = Math.abs(value).toString()
    if (width <= 0) return sign + abs
    return sign + abs.padStart(width, '0')
}

// ───────────────────────── 载荷生成 ─────────────────────────

/** 字符集组合（= 枚举 charset 上长度 ∈ [min,max] 的全部字符串）的理论条数 */
export function charsetBruteCount(charset: string, minLen: number, maxLen: number): number {
    const base = charset.length
    if (base === 0) return 0
    let total = 0
    for (let len = Math.max(1, minLen); len <= Math.max(minLen, maxLen); len++) {
        total += Math.pow(base, len)
        if (total > Number.MAX_SAFE_INTEGER / 2) return Number.MAX_SAFE_INTEGER
    }
    return total
}

/** 第 idx 个组合（长度 len，按 charset 序号做 base 进制展开） */
export function charsetBruteAt(charset: string, len: number, idx: number): string {
    const base = charset.length
    let n = idx
    let out = ''
    for (let i = 0; i < len; i++) {
        out = charset[n % base] + out
        n = Math.floor(n / base)
    }
    return out
}

/** 随机源默认实现（UI 侧用；单测注入确定化 rng） */
export function defaultRng(): Rng {
    return Math.random
}

const DIGITS = '0123456789'
const LOWER = 'abcdefghijklmnopqrstuvwxyz'
const UPPER = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ'

function randomFrom(charset: string, len: number, rng: Rng): string {
    let out = ''
    for (let i = 0; i < len; i++) out += charset[Math.floor(rng() * charset.length) % charset.length]
    return out
}

/** 随机十六进制的字符集（小写；与 encodeHex 的输出风格一致） */
const HEX_LOWER = DIGITS + 'abcdef'

/** 用注入的 rng 生成一个 v4 格式 UUID（version=4、variant∈[89ab]，单测可确定化） */
export function uuidV4From(rng: Rng): string {
    let s = ''
    for (let i = 0; i < 32; i++) s += HEX_LOWER[Math.floor(rng() * 16) % 16]
    const variant = '89ab'[Math.floor(rng() * 4) % 4]
    return `${s.slice(0, 8)}-${s.slice(8, 12)}-4${s.slice(13, 16)}-${variant}${s.slice(17, 20)}-${s.slice(20, 32)}`
}

/**
 * 大小写变体（2026-10-06 新增载荷源）：对每个基础词生成常见大小写组合——
 * 原样 / 全大写 / 全小写 / 首字母大写 / 逐位单独大写，Set 去重保序。
 * 条数线性（每行 ≤ 长度 + 3），不像全组合那样 2^n 爆炸。
 */
export function caseVariantsOf(word: string): string[] {
    const w = String(word ?? '').trim()
    if (!w) return []
    const out = [w, w.toUpperCase(), w.toLowerCase()]
    out.push(w.charAt(0).toUpperCase() + w.slice(1).toLowerCase())
    for (let i = 0; i < w.length; i++) {
        const up = w.charAt(i).toUpperCase()
        if (up === w.charAt(i)) continue
        out.push(w.slice(0, i).toLowerCase() + up + w.slice(i + 1).toLowerCase())
    }
    return Array.from(new Set(out))
}

/** 常见形近/音近字符映射（leet）：爆破时对字典做替换的常用套路 */
const LEET_MAP: Record<string, string> = {
    a: '4', b: '8', e: '3', g: '9', i: '1', l: '1', o: '0', s: '5', t: '7', z: '2',
    A: '4', B: '8', E: '3', G: '9', I: '1', L: '1', O: '0', S: '5', T: '7', Z: '2',
}

/** 字符替换（2026-10-06 新增载荷源）：把每行里的可映射字符整体替换（a→4 e→3 i→1 o→0 s→5 …） */
export function leetSubstitute(word: string): string {
    return String(word ?? '').replace(/[abegilostzABEGILOSTZ]/g, (ch) => LEET_MAP[ch] ?? ch)
}

/** 日期 → yyyy-MM-dd（按天推进用） */
function fmtDate(d: Date, pattern: string): string {
    const yyyy = String(d.getUTCFullYear())
    const MM = String(d.getUTCMonth() + 1).padStart(2, '0')
    const dd = String(d.getUTCDate()).padStart(2, '0')
    const HH = String(d.getUTCHours()).padStart(2, '0')
    const mm = String(d.getUTCMinutes()).padStart(2, '0')
    const ss = String(d.getUTCSeconds()).padStart(2, '0')
    return pattern
        .replace(/yyyy/g, yyyy)
        .replace(/MM/g, MM)
        .replace(/dd/g, dd)
        .replace(/HH/g, HH)
        .replace(/mm/g, mm)
        .replace(/ss/g, ss)
}

function parseDate(s: string): Date | null {
    const t = String(s || '').trim()
    if (!t) return null
    const m = t.match(/^(\d{4})[-/]?(\d{2})?[-/]?(\d{2})?/)
    if (!m) return null
    const y = Number(m[1])
    const mo = Number(m[2] || '1')
    const d = Number(m[3] || '1')
    const dt = new Date(Date.UTC(y, mo - 1, d))
    return isNaN(dt.getTime()) ? null : dt
}

/** 该载荷源的条数上限：文本派生型（列表/文件/大小写变体/字符替换）走 20 万，生成型走 100 万 —— 见 bruteTypes.ts 说明 */
export function payloadCapOf(src: PayloadSource): number {
    switch (src.kind) {
        case 'file':
        case 'list':
        case 'caseVariants':
        case 'charSub':
            return MAX_TEXT_PAYLOADS
        default:
            return MAX_GENERATED_PAYLOADS
    }
}

/** DNSLog 通配符随机字符集：与 TestSecVulnService 的 defDnslogAlphabet 同源（排除易混淆 0/O、1/I/L 等） */
export const DNSLOG_ALPHABET = 'abcdefghjkmnpqrstuvwxyz23456789'

/**
 * 只算条数、不真正生成（界面上的"载荷条数/总请求数"预览用；随机型/序列型可当场算出）。
 * 与 generateFromSource 的口径保持一致：**都按载荷源类型选上限**（见 payloadCapOf）。
 */
export function sourceSize(src: PayloadSource): number {
    const limit = payloadCapOf(src)
    const cut = (n: number) => Math.max(0, Math.min(Math.trunc(n), limit))
    switch (src.kind) {
        case 'file': return cut(splitLines(src.fileText).length)
        case 'list': return cut(splitLines(src.listText).length)
        case 'dnslog':
            // 通配符数量上限：模板里 * 的个数决定单域名随机度；0 个 * 时整批同值只算 1 条
            return cut(src.dnslogDomain.includes('*') ? src.randCount : 1)
        case 'repeatStr':
            return String(src.repeatText || '').trim() ? 1 : 0
        case 'timestamp':
            return isNaN(new Date(String(src.tsStart || '').trim().replace(' ', 'T')).getTime())
                ? 0
                : cut(Math.max(1, Math.trunc(src.tsCount) || 1))
        case 'cidr': {
            const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})(?:\/(\d{1,2}))?$/.exec(String(src.cidrText || '').trim())
            if (!m) return 0
            const prefix = m[5] === undefined ? 32 : Number(m[5])
            if (Number(m[5] ?? 32) > 32 || [m[1], m[2], m[3], m[4]].some((x) => Number(x) > 255)) return 0
            return cut(2 ** (32 - Math.max(0, prefix)))
        }
        case 'randomDigits':
        case 'randomLetters':
        case 'randomAlnum':
        case 'randomHex':
        case 'randomUuid':
            return cut(src.randCount)
        case 'sequence': {
            const step = Number.isFinite(src.seqStep) && src.seqStep !== 0 ? Math.abs(Math.trunc(src.seqStep)) : 1
            const start = Math.trunc(src.seqStart)
            const end = Math.trunc(src.seqEnd)
            if (start === end) return 1
            const span = Math.abs(end - start)
            return cut(Math.floor(span / step) + 1)
        }
        case 'charsetBrute':
            return cut(charsetBruteCount(src.charset || '', src.bruteMinLen, src.bruteMaxLen))
        case 'caseVariants': {
            let n = 0
            for (const line of splitLines(src.listText)) n += caseVariantsOf(line).length
            return cut(n)
        }
        case 'charSub':
            return cut(splitLines(src.listText).length)
        case 'dateRange': {
            const s = parseDate(src.dateStart)
            const e = parseDate(src.dateEnd)
            if (!s || !e) return 0
            const stepDays = Math.max(1, Math.trunc(src.dateStepDays) || 1)
            const days = Math.floor(Math.abs(e.getTime() - s.getTime()) / 86400000)
            return cut(Math.floor(days / stepDays) + 1)
        }
        case 'nullPayload':
            return cut(src.nullCount)
        default:
            return 0
    }
}

/** 按载荷源生成**原始** payload 数组（未经过处理链）。
 * 随机型依赖 rng（同一 rng 序列下可复现，便于单测）；超大集合按该类型的上限截断（见 payloadCapOf）。
 */
export function generateFromSource(src: PayloadSource, rng: Rng = defaultRng()): string[] {
    const out: string[] = []
    const cap = payloadCapOf(src)
    switch (src.kind) {
        case 'file':
            return splitLines(src.fileText).slice(0, cap)
        case 'list':
            return splitLines(src.listText).slice(0, cap)

        case 'dnslog': {
            // DNSLog 载荷（3.534）：域名模板里的每个 `*` 替换为一个随机字符（字母表与
            // TestSecVulnService 的 defDnslogAlphabet 同源，排除易混淆字符）——
            // `AAAAA*.dns.xxx` → `AAAAAx7k.dns.xxx`；无 `*` 时整批同值只生成 1 条。
            // 节点发送后按 v 前缀 oracle 通道校验是否被解析（命中 → 结果行 DNSLog 标志）。
            const tpl = String(src.dnslogDomain || '').trim()
            if (!tpl) return out
            if (!tpl.includes('*')) return [tpl]
            const count = Math.max(0, Math.min(src.randCount, cap))
            for (let i = 0; i < count; i++) {
                out.push(tpl.replace(/\*/g, () => DNSLOG_ALPHABET[Math.floor(rng() * DNSLOG_ALPHABET.length)]))
            }
            return out
        }

        case 'repeatStr': {
            // 重复字符串（3.535）：文本 × 次数拼接成**一条**载荷（长度上限 10MB 保护）
            const text = String(src.repeatText || '')
            if (!text) return out
            const n = Math.max(1, Math.trunc(src.repeatCount) || 1)
            const maxLen = 10_000_000
            const safeN = text.length > 0 ? Math.min(n, Math.ceil(maxLen / text.length)) : n
            out.push(text.repeat(Math.max(1, safeN)))
            return out
        }

        case 'timestamp': {
            // 时间戳（3.535）：起始时间 + 步长秒 + 数量；输出 str（yyyy-MM-dd HH:mm:ss）/epoch/epochMs
            const start = new Date(String(src.tsStart || '').trim().replace(' ', 'T'))
            if (isNaN(start.getTime())) return out
            const step = Math.max(1, Math.trunc(src.tsStepSec) || 1)
            const count = Math.max(1, Math.min(Math.trunc(src.tsCount) || 1, cap))
            for (let i = 0; i < count; i++) {
                const ms = start.getTime() + i * step * 1000
                if (src.tsFormat === 'epoch') out.push(String(Math.floor(ms / 1000)))
                else if (src.tsFormat === 'epochMs') out.push(String(ms))
                else {
                    const d = new Date(ms)
                    const p2 = (x: number) => String(x).padStart(2, '0')
                    out.push(`${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())} ${p2(d.getHours())}:${p2(d.getMinutes())}:${p2(d.getSeconds())}`)
                }
            }
            return out
        }

        case 'cidr': {
            // CIDR 网络地址（3.535）：展开 IPv4 网段内地址（含网络/广播地址，语义透明；
            // 数量受单源上限截断 —— /8 这类大网段只会生成前 cap 个）。仅支持 IPv4。
            const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})(?:\/(\d{1,2}))?$/.exec(String(src.cidrText || '').trim())
            if (!m) return out
            const oct = [m[1], m[2], m[3], m[4]].map((x) => Number(x))
            if (oct.some((x) => x > 255)) return out
            const prefix = m[5] === undefined ? 32 : Number(m[5])
            if (prefix < 0 || prefix > 32) return out
            const baseNum = ((oct[0] << 24) | (oct[1] << 16) | (oct[2] << 8) | oct[3]) >>> 0
            const hostBits = 32 - prefix
            const total = hostBits >= 32 ? 4294967296 : 2 ** hostBits
            const count = Math.min(total, cap)
            for (let i = 0; i < count; i++) {
                const v = (baseNum + i) >>> 0
                out.push(`${(v >>> 24) & 255}.${(v >>> 16) & 255}.${(v >>> 8) & 255}.${v & 255}`)
            }
            return out
        }

        case 'randomDigits': {
            const count = Math.max(0, Math.min(src.randCount, cap))
            const len = Math.max(1, src.randLen)
            for (let i = 0; i < count; i++) out.push(randomFrom(DIGITS, len, rng))
            return out
        }
        case 'randomLetters': {
            const count = Math.max(0, Math.min(src.randCount, cap))
            const len = Math.max(1, src.randLen)
            const charset = src.letterCase === 'lower' ? LOWER : src.letterCase === 'upper' ? UPPER : LOWER + UPPER
            for (let i = 0; i < count; i++) out.push(randomFrom(charset, len, rng))
            return out
        }
        case 'randomAlnum': {
            const count = Math.max(0, Math.min(src.randCount, cap))
            const len = Math.max(1, src.randLen)
            const charset = LOWER + UPPER + DIGITS
            for (let i = 0; i < count; i++) out.push(randomFrom(charset, len, rng))
            return out
        }
        case 'randomHex': {
            const count = Math.max(0, Math.min(src.randCount, cap))
            const len = Math.max(1, src.randLen)
            for (let i = 0; i < count; i++) out.push(randomFrom(HEX_LOWER, len, rng))
            return out
        }
        case 'randomUuid': {
            const count = Math.max(0, Math.min(src.randCount, cap))
            for (let i = 0; i < count; i++) out.push(uuidV4From(rng))
            return out
        }
        case 'caseVariants': {
            for (const line of splitLines(src.listText)) {
                for (const v of caseVariantsOf(line)) {
                    if (out.length >= cap) return out
                    out.push(v)
                }
            }
            return out
        }
        case 'charSub': {
            for (const line of splitLines(src.listText)) {
                if (out.length >= cap) return out
                out.push(leetSubstitute(line))
            }
            return out
        }
        case 'sequence': {
            let step = Number.isFinite(src.seqStep) && src.seqStep !== 0 ? Math.abs(Math.trunc(src.seqStep)) : 1
            const start = Math.trunc(src.seqStart)
            const end = Math.trunc(src.seqEnd)
            if (start <= end) {
                for (let v = start; v <= end && out.length < cap; v += step) out.push(padNumber(v, src.seqPad))
            } else {
                for (let v = start; v >= end && out.length < cap; v -= step) out.push(padNumber(v, src.seqPad))
            }
            return out
        }
        case 'charsetBrute': {
            const charset = src.charset || ''
            if (!charset) return out
            const minLen = Math.max(1, Math.trunc(src.bruteMinLen))
            const maxLen = Math.max(minLen, Math.trunc(src.bruteMaxLen))
            outer:
            for (let len = minLen; len <= maxLen; len++) {
                const count = Math.pow(charset.length, len)
                for (let i = 0; i < count; i++) {
                    out.push(charsetBruteAt(charset, len, i))
                    if (out.length >= cap) break outer
                }
            }
            return out
        }
        case 'dateRange': {
            const start = parseDate(src.dateStart)
            const end = parseDate(src.dateEnd)
            if (!start || !end) return out
            const stepDays = Math.max(1, Math.trunc(src.dateStepDays) || 1)
            const asc = start.getTime() <= end.getTime()
            const cursor = new Date(start.getTime())
            const limit = end.getTime()
            let guard = 0
            while ((asc ? cursor.getTime() <= limit : cursor.getTime() >= limit) && guard < cap) {
                out.push(fmtDate(cursor, src.dateFormat || 'yyyy-MM-dd'))
                cursor.setUTCDate(cursor.getUTCDate() + (asc ? stepDays : -stepDays))
                guard++
            }
            return out
        }
        case 'nullPayload': {
            const count = Math.max(0, Math.min(src.nullCount, cap))
            for (let i = 0; i < count; i++) out.push(EMPTY_PAYLOAD)
            return out
        }
        default:
            return out
    }
}

// ───────────────────────── payload 处理链 ─────────────────────────

/** 处理链种类名 → 标准算法名（'hashMd5' → 'md5'） */
const HASH_NAME: Record<string, string> = {
    hashMd2: 'md2', hashMd4: 'md4', hashMd5: 'md5',
    hashSha1: 'sha1', hashSha256: 'sha256', hashSha384: 'sha384', hashSha512: 'sha512',
}

/** 标准算法名 → WebCrypto 算法名（MD 系列为纯 TS，不在表内） */
const SHA_ALGO: Record<string, 'SHA-1' | 'SHA-256' | 'SHA-384' | 'SHA-512'> = {
    sha1: 'SHA-1',
    sha256: 'SHA-256',
    sha384: 'SHA-384',
    sha512: 'SHA-512',
}

/** Electron 主进程 hash 回退（Node 单测无 window 时返回 null） */
async function ipcHashHex(kind: string, text: string): Promise<string | null> {
    const api: any = (globalThis as any).window?.api
    const algorithm = kind.replace(/^hash/, '').toLowerCase()
    if (!api?.crypto?.createHash) return null
    try {
        const h = api.crypto.createHash(algorithm)
        h.update(strToUtf8Bytes(text))
        const hex = await h.digest('hex')
        return typeof hex === 'string' ? hex : null
    } catch {
        return null
    }
}

/** 计算 hash（md2/md4/md5 纯 TS；sha* 走 WebCrypto，失败回退主进程）
 *  入参是处理链里的种类名（hashMd5 等），也兼容不带 hash 前缀的写法（md5 等）。 */
export async function hashHex(kind: string, text: string): Promise<string> {
    const key = String(kind || '')
    const name = HASH_NAME[key] || key.toLowerCase()
    const compact = compactHashHex(name, text)
    if (compact) return compact
    const algo = SHA_ALGO[name]
    if (algo) {
        const viaSubtle = await shaHexViaSubtle(algo, strToUtf8Bytes(text))
        if (viaSubtle) return viaSubtle
        const viaIpc = await ipcHashHex(name, text)
        if (viaIpc) return viaIpc
        throw new Error('SHA unavailable: ' + algo)
    }
    throw new Error('unknown hash: ' + kind)
}

/** JS 处理器编译缓存（同一段源码只编译一次） */
const jsFnCache = new Map<string, (payload: string) => unknown>()

/**
 * 编译用户 JS 处理器。
 * 约定：函数体里可直接使用变量 `payload`，用 `return` 返回处理结果。
 * 例：`return payload.toUpperCase()`。
 */
export function compileJsProcessor(code: string): (payload: string) => unknown {
    const body = String(code || '')
    const hit = jsFnCache.get(body)
    if (hit) return hit
    // eslint-disable-next-line no-new-func
    const fn = new Function('payload', body) as (payload: string) => unknown
    jsFnCache.set(body, fn)
    return fn
}

/** 单个处理规则：应用一次（异步，因为 SHA 系列是异步的） */
export async function applyProcessor(value: string, proc: PayloadProcessor): Promise<string> {
    const v = String(value ?? '')
    switch (proc.kind) {
        case 'prefix':
            return (proc.arg1 || '') + v
        case 'suffix':
            return v + (proc.arg1 || '')
        case 'upper':
            return v.toUpperCase()
        case 'lower':
            return v.toLowerCase()
        case 'encodeBase64':
            return bytesToBase64(strToUtf8Bytes(v))
        case 'encodeUrl':
            return encodeURIComponent(v)
        case 'encodeUrlAll':
            // URL 编码数字字母（全编码）：字母数字也按 UTF-8 字节 %XX（Burp 的 URL-encode all characters）
            return toHexText(v).replace(/../g, (h) => '%' + h.toUpperCase())
        case 'encodeHtml':
            return escapeHtmlText(v)
        case 'encodeHex':
            return toHexText(v)
        case 'replace': {
            const find = proc.arg1 ?? ''
            const to = proc.arg2 ?? ''
            if (!find) return v
            if (proc.useRegex) {
                try {
                    const re = new RegExp(find, proc.caseInsensitive ? 'gi' : 'g')
                    return v.replace(re, to)
                } catch {
                    return v
                }
            }
            if (proc.caseInsensitive) {
                const re = new RegExp(find.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gi')
                return v.replace(re, to)
            }
            return v.split(find).join(to)
        }
        case 'hashMd2':
        case 'hashMd4':
        case 'hashMd5':
        case 'hashSha1':
        case 'hashSha256':
        case 'hashSha384':
        case 'hashSha512':
            return await hashHex(proc.kind, v)
        case 'js': {
            if (!String(proc.arg1 || '').trim()) return v
            const fn = compileJsProcessor(proc.arg1)
            const r = fn(v)
            return r === undefined || r === null ? '' : String(r)
        }
        default:
            return v
    }
}

/** 这些处理器是同步的（不含 SHA / JS）；整条链只有它们时可以走同步快路径 */
const SYNC_PROC_KINDS = new Set([
    'prefix', 'suffix', 'replace', 'upper', 'lower',
    'encodeBase64', 'encodeUrl', 'encodeUrlAll', 'encodeHtml', 'encodeHex',
])

/**
 * 同步版处理链：链里**不含异步处理器**时可用（返回 null 表示必须走异步版）。
 * 为什么要它：百万级载荷逐条 `await` 会产生百万次微任务，光调度就要一两秒；
 * 纯同步链（前缀/后缀/替换/大小写/编码）是完全等价的同步计算，直接算完即可。
 */
export function applyProcessorsSync(value: string, processors: PayloadProcessor[]): string | null {
    let cur = String(value ?? '')
    for (const p of processors || []) {
        if (!SYNC_PROC_KINDS.has(p.kind)) return null
        // 复用同一套实现，保证与异步版逐字一致（这里不会真的 await）
        cur = runSyncProcessor(cur, p)
    }
    return cur
}

/** 同步处理器的实现（与 applyProcessor 的同名分支保持一致） */
function runSyncProcessor(v: string, proc: PayloadProcessor): string {
    switch (proc.kind) {
        case 'prefix': return (proc.arg1 || '') + v
        case 'suffix': return v + (proc.arg1 || '')
        case 'upper': return v.toUpperCase()
        case 'lower': return v.toLowerCase()
        case 'encodeBase64': return bytesToBase64(strToUtf8Bytes(v))
        case 'encodeUrl': return encodeURIComponent(v)
        case 'encodeUrlAll':
            return toHexText(v).replace(/../g, (h) => '%' + h.toUpperCase())
        case 'encodeHtml': return escapeHtmlText(v)
        case 'encodeHex': return toHexText(v)
        case 'replace': {
            const find = proc.arg1 ?? ''
            const to = proc.arg2 ?? ''
            if (!find) return v
            if (proc.useRegex) {
                try {
                    const re = new RegExp(find, proc.caseInsensitive ? 'gi' : 'g')
                    return v.replace(re, to)
                } catch { return v }
            }
            if (proc.caseInsensitive) {
                const re = new RegExp(find.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gi')
                return v.replace(re, to)
            }
            return v.split(find).join(to)
        }
        default: return v
    }
}

/** 是否整条链都能同步算（界面据此决定"逐条 await"还是"一口气算完"） */
export function canProcessSync(processors: PayloadProcessor[]): boolean {
    return (processors || []).every((p) => SYNC_PROC_KINDS.has(p.kind))
}

/** 依次应用整条处理链（空链直接返回原值） */
export async function applyProcessors(value: string, processors: PayloadProcessor[]): Promise<string> {
    let cur = String(value ?? '')
    for (const p of processors || []) cur = await applyProcessor(cur, p)
    return cur
}

/**
 * 「按分隔符拆分」模式的预览：每行**先**按分隔符拆成 parts 段、**再**逐段走处理链，
 * 与 BruteForceModule.buildPayloads 的拆分分支同口径（先处理再拆会把加过前缀的第一段拆错）。
 * 返回值按**列**组织（cols[i] = 第 i 个变量的前 limit 条），UI 直接一列一个变量铺开。
 * 拆行规则复用 splitSharedLine（段数不足补空、超出时最后一段吃掉剩余）。
 */
export async function previewSplitPayloads(
    src: PayloadSource,
    parts: number,
    delimiter: string,
    limit = 5,
): Promise<{ cols: string[][]; final: string[][]; error: string }> {
    const lines = generateFromSource(src).slice(0, Math.max(0, limit))
    const n = Math.max(1, parts)
    const raw: string[][] = Array.from({ length: n }, () => [])
    const final: string[][] = Array.from({ length: n }, () => [])
    try {
        for (const line of lines) {
            const segs = splitSharedLine(line, n, delimiter)
            for (let i = 0; i < n; i++) {
                raw[i].push(segs[i] ?? '')
                final[i].push(await applyProcessors(segs[i] ?? '', src.process))
            }
        }
        return { cols: raw, final, error: '' }
    } catch (e: any) {
        return { cols: raw, final, error: e?.message || String(e) }
    }
}

/** 预览：生成 + 处理，取前 limit 条（UI 展示用；hash 等异步处理只对预览条数做） */
export async function previewPayloads(src: PayloadSource, limit = 10, rng: Rng = defaultRng()): Promise<{ raw: string[]; final: string[]; error: string }> {
    const raw = generateFromSource(src, rng)
    const head = raw.slice(0, Math.max(0, limit))
    const final: string[] = []
    try {
        for (const v of head) final.push(await applyProcessors(v, src.process))
        return { raw: head, final, error: '' }
    } catch (e: any) {
        return { raw: head, final, error: e?.message || String(e) }
    }
}
