/**
 * @file encodingOperations.ts
 * @description 编码/解码操作逻辑模块
 *
 * 包含所有具体的编码/解码方法实现，对外暴露：
 *   - encodeText(text, method, inEncoding)   → Promise<string>
 *   - encodeByLine(lines, method, enc)       → Promise<string>
 *   - encodeWhole(text, method, enc)         → Promise<string>
 *   - decodeByLine(lines, method, inEnc, outEnc) → Promise<string>
 *   - decodeWhole(text, method, inEnc, outEnc)   → Promise<string>
 *   - ALL_METHODS                            → string[]  所有可用方法列表
 */

import {
    AutoToDecode,
    bytesToBase64,
    base64ToBytes,
    computeHash,
} from './encodingTool'
import { tt } from './utils/i18nText.ts'

// ─────────────────────────────────────────────────────────────────
// 常量：所有可以出现在 ALL 模式中的编码方法（哈希类只做编码）
// ─────────────────────────────────────────────────────────────────

/** 支持编码操作的所有方法 */
export const ALL_ENCODE_METHODS: string[] = [
    'none', 'base64', 'url', 'url_alphanum', 'html', 'unicode', 'ansi_usc2',
    'binary', 'decimal', 'hex_0x_continuous', 'hex_continuous',
    'hex_0x_space', 'hex_space', 'u_encode_16', 'u_encode_10',
    'ansi_to_unicode', 'to_uppercase', 'to_lowercase', 'to_bytes',
    'zlib', 'gzip', 'deflate', 'brotli',
    'rgb_to_hex', 'hex_to_rgb',
    'pem_to_der', 'der_to_pem', 'pkcs7_to_x509',
    'json_format', 'js_format',
]

/** 支持解码操作的所有方法 */
export const ALL_DECODE_METHODS: string[] = [
    'none', 'base64', 'url', 'url_alphanum', 'html', 'unicode', 'ansi_usc2',
    'binary', 'decimal', 'hex_0x_continuous', 'hex_continuous',
    'hex_0x_space', 'hex_space', 'u_encode_16', 'u_encode_10',
    'ansi_to_unicode', 'to_bytes', 'to_timestamp_10', 'to_timestamp_13',
    'zlib', 'gzip', 'deflate', 'brotli',
    'rgb_to_hex', 'hex_to_rgb',
    'pem_to_der', 'der_to_pem', 'pkcs7_to_x509',
    'json_format', 'js_format',
]

/**
 * 字节类解码方法：
 * 需要先把"编码文本"按输入编码转成字节、解码还原字节后按输出编码解释成文本；
 * 文本级方法（HTML/Unicode转义/大小写/JSON/JS 等）不涉及编码转换。
 * 供"暴力输出编码"等功能判断当前方法是否适用。
 */
export const BYTE_DECODE_METHODS: string[] = [
    'base64', 'url', 'url_alphanum', 'binary', 'decimal',
    'hex_0x_continuous', 'hex_continuous', 'hex_0x_space', 'hex_space', 'to_bytes',
    'zlib', 'gzip', 'deflate', 'brotli',
]

// ─────────────────────────────────────────────────────────────────
// 内部辅助：将文本按 inEncoding 转为 Uint8Array
// ─────────────────────────────────────────────────────────────────

/*declare global {
    interface Window {
        api?: any
    }
}*/

/**
 * 将文本通过主进程编码服务转换为目标编码的字节数组。
 *
 * ⚠️ 必须调用 encode IPC（string → bytes），而不是 decode IPC（bytes → string）。
 * 修复前误用 decode：主进程会先把字符串按 UTF-8 转成 Buffer，
 * 再按指定编码“解码”这些 UTF-8 字节，得到乱码字符串
 * （例如“你好”在输入编码 GB2312 下会变成“浣犲ソ”），
 * 导致 Base64/Hex/URL 等字节类编码结果错误且永远无法解码回去。
 *
 * @param {string} text
 * @param {string} encoding - 如 'GBK'、'Auto'
 * @returns {Promise<Uint8Array>}
 */
async function textToBytes(text: string, encoding: string): Promise<Uint8Array> {
    // 守卫 window：单测（Node）环境没有主进程编码服务，直接按 UTF-8 走本地 TextEncoder
    const api: any = (typeof window !== 'undefined') ? (window as any).api : undefined
    const result = await api?.encode(text, encoding, '')
    if (!result) return new TextEncoder().encode(text)

    if (result.type === 'bytes') {
        return result.data instanceof Uint8Array ? result.data : new Uint8Array(result.data)
    }
    // type === 'text'：主进程异常兜底（encode 理论上只返回 bytes），按 UTF-8 编码为字节
    return new TextEncoder().encode(result.data ?? text)
}

/**
 * 将字节数组按 Latin-1（逐字节）还原为字符串。
 * 还原后每个字符的 charCodeAt 恒等于对应字节值（0-255），
 * 用于“编码文本 → 字节 → 解析”流程中保持原始字节不变，
 * 避免 TextDecoder('latin1') 把 0x80-0x9F 按 Windows-1252 映射导致字节丢失。
 *
 * @param {Uint8Array} bytes
 * @returns {string}
 */
function bytesToLatin1(bytes: Uint8Array): string {
    let result: string = ''
    const chunkSize: number = 8192
    for (let i: number = 0; i < bytes.length; i += chunkSize) {
        result += String.fromCharCode(...Array.from(bytes.subarray(i, i + chunkSize)))
    }
    return result
}

/**
 * 通过主进程 node:zlib 压缩字节数组（zlib/gzip/deflate/brotli）。
 *
 * @param {Uint8Array} bytes  - 要压缩的原始字节
 * @param {string} format     - 压缩格式：zlib / gzip / deflate / brotli
 * @returns {Promise<Uint8Array>} 压缩后的字节
 */
export async function compressBytes(bytes: Uint8Array, format: string): Promise<Uint8Array> {
    const result = await window.api?.compress?.(bytes, format)
    if (!result) throw new Error(tt('Enc.Err.CompressUnavailable'))
    if (result.error) throw new Error(result.error)
    return result.data instanceof Uint8Array ? result.data : new Uint8Array(result.data)
}

/**
 * 通过主进程 node:zlib 解压字节数组（zlib/gzip/deflate/brotli）。
 *
 * @param {Uint8Array} bytes  - 压缩后的字节
 * @param {string} format     - 压缩格式：zlib / gzip / deflate / brotli
 * @returns {Promise<Uint8Array>} 解压后的原始字节
 */
export async function decompressBytes(bytes: Uint8Array, format: string): Promise<Uint8Array> {
    const result = await window.api?.decompress?.(bytes, format)
    if (!result) throw new Error(tt('Enc.Err.DecompressUnavailable'))
    if (result.error) throw new Error(result.error)
    return result.data instanceof Uint8Array ? result.data : new Uint8Array(result.data)
}

/**
 * RGB 颜色文本 → #RRGGBB。
 * 支持格式：rgb(255, 85, 0) / 255,85,0 / 255 85 0 / 255，85，0（中文逗号）。
 *
 * @param {string} text
 * @returns {string} 如 #FF5500
 */
function rgbToHex(text: string): string {
    const m = text.match(/(\d{1,3})\s*[,，\s]\s*(\d{1,3})\s*[,，\s]\s*(\d{1,3})/)
    if (!m) throw new Error(tt('Enc.Err.RgbColor'))
    const clamp = (n: number) => Math.max(0, Math.min(255, n))
    const r = clamp(parseInt(m[1], 10))
    const g = clamp(parseInt(m[2], 10))
    const b = clamp(parseInt(m[3], 10))
    return '#' + [r, g, b].map((v: number) => v.toString(16).padStart(2, '0').toUpperCase()).join('')
}

/**
 * 十六进制颜色文本 → rgb(r, g, b)。
 * 支持格式：#FF5500 / 0xFF5500 / FF5500 / #F50（3 位缩写自动展开）。
 *
 * @param {string} text
 * @returns {string} 如 rgb(255, 85, 0)
 */
function hexToRgb(text: string): string {
    let hex: string = text.trim().replace(/^#/, '').replace(/^0x/i, '')
    if (/^[0-9a-fA-F]{3}$/.test(hex)) {
        hex = Array.from(hex).map((c: string) => c + c).join('')
    }
    if (!/^[0-9a-fA-F]{6}$/.test(hex)) {
        throw new Error(tt('Enc.Err.HexColor'))
    }
    const r = parseInt(hex.substring(0, 2), 16)
    const g = parseInt(hex.substring(2, 4), 16)
    const b = parseInt(hex.substring(4, 6), 16)
    return `rgb(${r}, ${g}, ${b})`
}

/**
 * 解析单个颜色字符串，统一返回结构化的 RGB 分量与两种展示文本。
 * 支持格式：
 *   - 十六进制：#DF00DF / 0xDF00DF / DF00DF / #D0D（3 位缩写自动展开）
 *   - RGB：RGB(223,0,223) / rgb(223, 0, 223) / 223,0,223 / 223 0 223 / 中文逗号
 *
 * @param {string} text - 待解析的颜色文本
 * @returns {{ r: number; g: number; b: number; hex: string; rgb: string } | null}
 *          解析成功返回颜色对象（hex 为大写 #RRGGBB，rgb 为 RGB(r,g,b)），失败返回 null
 */
export function parseColor(text: string): { r: number; g: number; b: number; hex: string; rgb: string } | null {
    const t: string = text.trim()
    if (!t) return null

    // 1) 优先按十六进制解析
    let hex: string = t.replace(/^#/, '').replace(/^0x/i, '')
    if (/^[0-9a-fA-F]{3}$/.test(hex)) {
        hex = Array.from(hex).map((c: string) => c + c).join('')
    }
    if (/^[0-9a-fA-F]{6}$/.test(hex)) {
        const r: number = parseInt(hex.substring(0, 2), 16)
        const g: number = parseInt(hex.substring(2, 4), 16)
        const b: number = parseInt(hex.substring(4, 6), 16)
        return { r, g, b, hex: '#' + hex.toUpperCase(), rgb: `RGB(${r},${g},${b})` }
    }

    // 2) 再按 RGB 分量解析
    const m: RegExpMatchArray | null = t.match(/(\d{1,3})\s*[,，\s]\s*(\d{1,3})\s*[,，\s]\s*(\d{1,3})/)
    if (m) {
        const clamp = (n: number) => Math.max(0, Math.min(255, n))
        const r: number = clamp(parseInt(m[1], 10))
        const g: number = clamp(parseInt(m[2], 10))
        const b: number = clamp(parseInt(m[3], 10))
        const hex2: string = '#' + [r, g, b].map((v: number) => v.toString(16).padStart(2, '0').toUpperCase()).join('')
        return { r, g, b, hex: hex2, rgb: `RGB(${r},${g},${b})` }
    }

    return null
}

/**
 * 解析多行颜色文本，返回所有可识别的颜色对象（自动忽略空行与无法解析的行）。
 * 供「颜色渲染」方法使用。
 *
 * @param {string} text - 可能包含多行颜色值的文本
 * @returns {Array<{ r: number; g: number; b: number; hex: string; rgb: string }>}
 */
export function parseColorList(text: string): Array<{ r: number; g: number; b: number; hex: string; rgb: string }> {
    return text
        .split(/\r?\n/)
        .map((line: string) => parseColor(line))
        .filter((c: { r: number; g: number; b: number; hex: string; rgb: string } | null): c is { r: number; g: number; b: number; hex: string; rgb: string } => !!c)
}

/**
 * 解析多种时间输入为 Date：
 *   - 纯数字：按位数识别为秒(10位)/毫秒(13位)/微秒(16位)/纳秒(18位)时间戳
 *   - 日期字符串：支持 YYYY/MM/DD、YYYY-MM-DD、ISO 格式（含 Z 时区、GMT/UTC 标记）
 */
function parseDateTime(text: string): Date | null {
    const t = text.trim()
    if (!t) return null

    // 纯数字时间戳
    if (/^\d+$/.test(t)) {
        const n = parseInt(t, 10)
        if (t.length <= 10) return new Date(n * 1000)         // 秒
        if (t.length <= 13) return new Date(n)                 // 毫秒
        if (t.length <= 16) return new Date(n / 1000)          // 微秒
        return new Date(n / 1000000)                            // 纳秒
    }

    // 统一 GMT → UTC（浏览器能识别 UTC 后缀）
    const normalized = t.replace(/\bGMT\b/gi, 'UTC')
    const d = new Date(normalized)
    if (!isNaN(d.getTime())) return d

    // 手动解析 YYYY/MM/DD 或 YYYY-MM-DD 加时分秒（无时区，按本地时间）
    const m = t.match(/(\d{4})[/-](\d{1,2})[/-](\d{1,2})[ T](\d{1,2}):(\d{2}):(\d{2})/)
    if (m) {
        return new Date(
            parseInt(m[1], 10), parseInt(m[2], 10) - 1, parseInt(m[3], 10),
            parseInt(m[4], 10), parseInt(m[5], 10), parseInt(m[6], 10),
        )
    }
    return null
}

/** 格式化为本地时间 YYYY/MM/DD HH:mm:ss */
function formatDateTime(date: Date): string {
    const p = (n: number) => n.toString().padStart(2, '0')
    return `${date.getFullYear()}/${p(date.getMonth() + 1)}/${p(date.getDate())} ${p(date.getHours())}:${p(date.getMinutes())}:${p(date.getSeconds())}`
}

/**
 * 时间戳/日期时间双向转换：
 *   - 输入纯数字时间戳 → 输出日期时间
 *   - 输入日期时间 → 输出秒/毫秒时间戳
 */
function timeConvert(text: string, unit: 's' | 'ms'): string {
    const d = parseDateTime(text)
    if (!d) return text
    if (/^\d+$/.test(text.trim())) return formatDateTime(d)
    const ms = d.getTime()
    return unit === 's' ? Math.floor(ms / 1000).toString() : ms.toString()
}

/**
 * 判断文本是否为「纯 HEX 字节串」（去掉空白/逗号/0x 前缀后为偶数长度的十六进制字符）。
 * 命中返回规范化后的 hex 字符串，否则返回 null。
 * 位运算的「输入」与「操作数」共用同一口径——否则编码结果（HEX）拷回输入框解码时
 * 会被当成文本再次运算，永远无法还原（2026-11-15 用户报障）。
 *
 * @param {string} text - 待判定文本
 * @returns {string | null} 规范化 hex 或 null
 */
function looksLikeHexBytes(text: string): string | null {
    const t: string = text.trim()
    if (!t) return null
    const hex: string = t.replace(/[\s,，]/g, '').replace(/^(0x|0X|#)/, '')
    if (hex.length >= 2 && hex.length % 2 === 0 && /^[0-9a-fA-F]+$/.test(hex)) {
        return hex
    }
    return null
}

function hexToBytes(hex: string): Uint8Array {
    const bytes: Uint8Array = new Uint8Array(hex.length / 2)
    for (let i = 0; i < bytes.length; i++) {
        bytes[i] = parseInt(hex.substring(i * 2, i * 2 + 2), 16)
    }
    return bytes
}

/**
 * 解析「附加」输入框的位运算操作数（密钥 / 掩码）为字节数组。
 * 优先按十六进制解析（去掉空格、逗号、0x/0X/# 前缀，要求偶数个十六进制字符），
 * 否则按 UTF-8 文本转字节。
 *
 * @param {string} operand - 附加框内容
 * @returns {Uint8Array}
 */
function parseOperandBytes(operand: string): Uint8Array {
    const hex: string | null = looksLikeHexBytes(operand)
    if (hex !== null) return hexToBytes(hex)
    // 不是纯十六进制，按 UTF-8 文本处理
    return new TextEncoder().encode(operand.trim())
}

/**
 * 位运算：XOR（异或）/ OR（或）/ NOT（非），支持编码（isDecode=false）与解码（isDecode=true）。
 *  - xor：输入字节 ⊕ 操作数字节（操作数循环使用）——自逆，编码→解码可完整还原
 *  - not：输入字节按位取反（~b & 0xFF）——自逆
 *  - or 编码：输入字节 | 操作数字节
 *  - or 解码：OR 不可逆（y=x|k 无法唯一还原 x），执行**反向按位清除** y & ~k
 *    （可还原 k 为 0 位上的原值；k 为 1 位上 x 的原值信息已丢失），
 *    调用方应展示「OR 不可逆」提示并建议改用 XOR。
 *
 * 输入字节来源（2026-11-15 修复）：inEncoding='Auto' 时先按 HEX 嗅探
 * （与操作数 parseOperandBytes 同口径）——编码结果（HEX 串）拷回输入框解码才能还原；
 * 未命中 HEX 再按 inEncoding 文本转字节。
 *
 * @param {string} input      - 输入文本
 * @param {string} operand    - 附加框操作数（xor/or 必须，not 忽略）
 * @param {'xor'|'or'|'not'} op - 运算类型
 * @param {string} inEncoding - 输入编码（文本转字节使用的字符集）
 * @param {boolean} isDecode  - 是否为解码方向（影响 or 的语义）
 * @returns {Promise<{bytes: Uint8Array; inputHexParsed: boolean; orReverse: boolean}>}
 *          bytes=结果字节；inputHexParsed=输入被按 HEX 解析；orReverse=执行了 OR 反向清除
 */
export async function bitwiseOperation(
    input: string,
    operand: string,
    op: 'xor' | 'or' | 'not',
    inEncoding: string,
    isDecode: boolean = false,
): Promise<{ bytes: Uint8Array; inputHexParsed: boolean; orReverse: boolean }> {
    // 输入字节：Auto 模式先嗅探 HEX（编码输出即 HEX，拷回输入框必须按字节还原）
    let inputBytes: Uint8Array
    let inputHexParsed = false
    const hex: string | null = (inEncoding === 'Auto') ? looksLikeHexBytes(input) : null
    if (hex !== null) {
        inputBytes = hexToBytes(hex)
        inputHexParsed = true
    } else {
        inputBytes = await textToBytes(input, inEncoding)
    }
    const out: Uint8Array = new Uint8Array(inputBytes.length)

    // NOT：单操作数，逐个字节取反（自逆）
    if (op === 'not') {
        for (let i = 0; i < inputBytes.length; i++) {
            out[i] = (~inputBytes[i]) & 0xFF
        }
        return { bytes: out, inputHexParsed, orReverse: false }
    }

    // XOR / OR：需要第二个操作数
    const opBytes: Uint8Array = parseOperandBytes(operand)
    if (!opBytes.length) {
        throw new Error(tt('Enc.Err.MissingXorOperand'))
    }

    let orReverse = false
    for (let i = 0; i < inputBytes.length; i++) {
        const b: number = opBytes[i % opBytes.length]
        if (op === 'xor') {
            out[i] = inputBytes[i] ^ b // 自逆：编码/解码同一运算
        } else if (isDecode) {
            out[i] = inputBytes[i] & (~b) & 0xFF // OR 解码：反向按位清除（不可逆，见函数头）
            orReverse = true
        } else {
            out[i] = inputBytes[i] | b
        }
    }
    return { bytes: out, inputHexParsed, orReverse }
}

// ─────────────────────────────────────────────────────────────────
// 证书格式转换（纯浏览器 JS，不依赖 openssl 等外部工具）
// 支持：PEM ↔ DER（自动识别证书类型）、PKCS#7 → X.509 证书提取
// 说明：
//   - DER 是二进制 ASN.1，文本框里以"十六进制"或"Base64"表示，自动识别；
//   - PEM 是 DER 的 Base64 封装（-----BEGIN ...-----），标签自动推断；
//   - PKCS#7(PEM/DER) 与 X.509 之间可转换；PKCS#12 是加密容器，
//     需要密码解密，按约定不内置实现。
// ─────────────────────────────────────────────────────────────────

/** OID 文本 → DER 内容字节（如 "1.2.840.113549.1.7.2"） */
function certOidBytes(oid: string): number[] {
    const parts = oid.split('.').map(Number)
    const out: number[] = [parts[0] * 40 + parts[1]]
    for (const n of parts.slice(2)) {
        const tmp: number[] = [n & 0x7f]
        let v = n >> 7
        while (v > 0) {
            tmp.push((v & 0x7f) | 0x80)
            v >>= 7
        }
        out.push(...tmp.reverse())
    }
    return out
}

interface CertTlv {
    tag: number
    contentStart: number
    contentEnd: number
    end: number
}

/** 读取一个 DER TLV（单字节短标签，覆盖证书所需全部标签） */
function certReadTlv(bytes: Uint8Array, off: number): CertTlv {
    const tag = bytes[off]
    let i = off + 1
    let len = bytes[i]
    let lenBytes = 0 // 短格式长度没有"长度字节数"字段
    if (len & 0x80) {
        lenBytes = len & 0x7f
        len = 0
        for (let j = 0; j < lenBytes; j++) len = len * 256 + bytes[i + 1 + j]
    }
    const contentStart = i + 1 + lenBytes
    return { tag, contentStart, contentEnd: contentStart + len, end: contentStart + len }
}

/** 遍历 DER（递归进入 SEQUENCE/SET），供 OID 检测使用 */
function certWalk(bytes: Uint8Array, fn: (t: CertTlv, cur: Uint8Array) => void): void {
    let off = 0
    while (off < bytes.length) {
        const t = certReadTlv(bytes, off)
        fn(t, bytes)
        if (t.tag === 0x30 || t.tag === 0x31) {
            certWalk(bytes.subarray(t.contentStart, t.contentEnd), fn)
        }
        off = t.end
    }
}

/** DER 中是否包含指定 OID */
function certContainsOid(bytes: Uint8Array, oid: string): boolean {
    const oidContent = certOidBytes(oid)
    let found = false
    certWalk(bytes, (t: CertTlv, cur: Uint8Array) => {
        if (found) return
        if (t.tag === 0x06 && t.contentEnd - t.contentStart === oidContent.length) {
            let eq = true
            for (let i = 0; i < oidContent.length; i++) {
                if (cur[t.contentStart + i] !== oidContent[i]) {
                    eq = false
                    break
                }
            }
            if (eq) found = true
        }
    })
    return found
}

/** PEM 文本 → DER 字节（自动解析 BEGIN/END 块） */
function certPemToDer(text: string): Uint8Array {
    const m = text.match(/-----BEGIN [A-Z0-9 ]+-----([\s\S]*?)-----END [A-Z0-9 ]+-----/)
    if (!m) throw new Error(tt('Enc.Err.PemBlock'))
    const b64 = m[1].replace(/\s+/g, '')
    if (!b64) throw new Error(tt('Enc.Err.PemEmpty'))
    const padded = b64 + '='.repeat((4 - (b64.length % 4)) % 4)
    return base64ToBytes(padded)
}

/** 十六进制文本 → DER 字节 */
function certHexToDer(text: string): Uint8Array {
    const clean = text.replace(/\s+/g, '').replace(/^0x/i, '')
    if (!/^[0-9a-fA-F]+$/.test(clean) || clean.length % 2 !== 0) {
        throw new Error(tt('Enc.Err.DerHex'))
    }
    const out = new Uint8Array(clean.length / 2)
    for (let i = 0; i < out.length; i++) out[i] = parseInt(clean.substr(i * 2, 2), 16)
    return out
}

/** DER 字节 → 大写连续十六进制 */
function certDerToHex(der: Uint8Array): string {
    return Array.from(der).map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join('')
}

/** 根据 DER 结构自动识别 PEM 标签（无需用户指定来源格式） */
function certDetectLabel(der: Uint8Array): string {
    // PKCS#7：包含 signedData OID
    if (certContainsOid(der, '1.2.840.113549.1.7.2')) return 'PKCS7'

    // X.509 证书：SEQUENCE { tbs(SEQUENCE), 签名算法(SEQUENCE), 签名(BIT STRING) }
    let top: CertTlv
    try {
        top = certReadTlv(der, 0)
    } catch {
        return 'CERTIFICATE'
    }
    if (top.tag === 0x30 && top.end === der.length && top.contentEnd - top.contentStart >= 3) {
        const child1 = certReadTlv(der, top.contentStart)
        if (child1.tag === 0x30 && top.contentEnd - child1.end >= 2) {
            const child2 = certReadTlv(der, child1.end)
            if (child2.tag === 0x30 && top.contentEnd - child2.end >= 2) {
                const child3 = certReadTlv(der, child2.end)
                if (child3.tag === 0x03) return 'CERTIFICATE'
            }
        }
    }
    // 私钥等
    if (certContainsOid(der, '1.2.840.113549.1.1.1')) return 'PRIVATE KEY'
    return 'CERTIFICATE'
}

/** DER 字节 → PEM 文本（64 字符换行） */
function certDerToPem(der: Uint8Array, label: string): string {
    const b64 = bytesToBase64(der)
    const lines = b64.match(/.{1,64}/g) || []
    return `-----BEGIN ${label}-----\n${lines.join('\n')}\n-----END ${label}-----\n`
}

/** 输入可能是 PEM / DER 十六进制 / DER Base64，统一还原为 DER 字节（自动识别） */
function certInputToDer(text: string): Uint8Array {
    if (/-----BEGIN [A-Z0-9 ]+-----/.test(text)) return certPemToDer(text)
    const clean = text.replace(/\s+/g, '')
    if (/^[0-9a-fA-F]+$/.test(clean) && clean.length % 2 === 0 && clean.length > 8) {
        return certHexToDer(clean)
    }
    const padded = clean + '='.repeat((4 - (clean.length % 4)) % 4)
    return base64ToBytes(padded)
}

/** PKCS#7（CMS SignedData）→ 提取内嵌 X.509 证书 → PEM 列表 */
function certPkcs7ExtractX509(input: string): string {
    const der = certInputToDer(input)
    const top = certReadTlv(der, 0)
    if (top.tag !== 0x30 || top.end !== der.length) throw new Error(tt('Enc.Err.NotDer'))

    // ContentInfo ::= SEQUENCE { contentType OID, [0] EXPLICIT SignedData }
    const oid = certReadTlv(der, top.contentStart)
    if (oid.tag !== 0x06 || !certContainsOid(der, '1.2.840.113549.1.7.2')) {
        throw new Error(tt('Enc.Err.NotPkcs7'))
    }
    const a0 = certReadTlv(der, oid.end)
    if (a0.tag !== 0xa0) throw new Error(tt('Enc.Err.Pkcs7NoContent'))
    const signedData = certReadTlv(der, a0.contentStart)
    if (signedData.tag !== 0x30) throw new Error(tt('Enc.Err.Pkcs7SignedDataFailed'))

    // SignedData 内查找 certificates：[0] IMPLICIT（标签 0xA0），内容为证书序列集合
    let off = signedData.contentStart
    const certs: Uint8Array[] = []
    while (off < signedData.contentEnd) {
        const child = certReadTlv(der, off)
        if (child.tag === 0xa0) {
            // IMPLICIT SET OF：content 里是逐个 Certificate SEQUENCE
            let cOff = child.contentStart
            while (cOff < child.contentEnd) {
                const c = certReadTlv(der, cOff)
                // 证书要保留完整 TLV（含 30 82 头部），不能只取 content
                if (c.tag === 0x30) certs.push(der.subarray(cOff, c.end))
                cOff = c.end
            }
        }
        off = child.end
    }
    if (!certs.length) throw new Error(tt('Enc.Err.Pkcs7NoCert'))
    return certs.map((c: Uint8Array) => certDerToPem(c, 'CERTIFICATE')).join('\n')
}

// ─────────────────────────────────────────────────────────────────
// JSON 格式化 / 压缩（供编解码方法复用）
// ─────────────────────────────────────────────────────────────────

/**
 * 格式化 JSON 字符串（美化，添加缩进）。
 * 清理特殊空白字符后再解析，失败时返回错误信息。
 *
 * @param {string} text
 * @returns {string}
 */
function jsonFormat(text: string): string {
    try {
        const cleaned = text.trim().replace(/[\u00A0\u1680\u2000-\u200B\u202F\u205F\u3000\uFEFF]/g, ' ')
        return JSON.stringify(JSON.parse(cleaned), null, 2)
    } catch (e: any) {
        return tt('Enc.Msg.JsonParseError', { msg: e.message })
    }
}

/**
 * 压缩 JSON 字符串（去除多余空格和换行）。
 *
 * @param {string} text
 * @returns {string}
 */
function jsonCompress(text: string): string {
    try {
        const cleaned = text.trim().replace(/[\u00A0\u1680\u2000-\u200B\u202F\u205F\u3000\uFEFF]/g, ' ')
        return JSON.stringify(JSON.parse(cleaned))
    } catch (e: any) {
        return tt('Enc.Msg.JsonParseError', { msg: e.message })
    }
}

/**
 * 格式化 JS/类 JS 代码（逐字符解析，添加缩进和换行）。
 *
 * @param {string} text
 * @returns {string}
 */
function jsFormat(text: string): string {
    try {
        const src = text.trim().replace(/[\u00A0\u1680\u2000-\u200B\u202F\u205F\u3000\uFEFF]/g, ' ')
        let indent: number = 0, result: string = '', inStr: boolean = false, strChar: string = ''

        for (let i: number = 0; i < src.length; i++) {
            const ch: string = src[i], prev: string = i > 0 ? src[i - 1] : ''

            // 字符串边界检测
            if ((ch === '"' || ch === "'" || ch === '`') && prev !== '\\') {
                inStr = inStr ? (ch === strChar ? !(inStr = false) || true : true) : (inStr = true, strChar = ch, true)
                result += ch; continue
            }

            if (inStr) { result += ch; continue }

            // 格式化逻辑
            if (ch === '{' || ch === '[')      { result += ch + '\n' + '  '.repeat(++indent) }
            else if (ch === '}' || ch === ']') { result += '\n' + '  '.repeat(--indent) + ch }
            else if (ch === ';')               { result += ch + '\n' + '  '.repeat(indent) }
            else if (ch === ',')               { result += ch + ' ' }
            else if (ch === ' ' && (prev === ' ' || prev === '\n')) { /* 跳过多余空格 */ }
            else                               { result += ch }
        }
        return result.trim()
    } catch { return text }
}

/**
 * 压缩 JS 代码（移除多余空白和操作符两侧空格）。
 *
 * @param {string} text
 * @returns {string}
 */
function jsCompress(text: string): string {
    try {
        return text.trim()
            .replace(/[\u00A0\u1680\u2000-\u200B\u202F\u205F\u3000\uFEFF]/g, ' ')
            .replace(/\s+/g, ' ')
            .replace(/\s*([{}[\]();,:])\s*/g, '$1')
            .replace(/\s*([=+\-*/<>!&|])\s*/g, '$1')
            .trim()
    } catch { return text }
}

// ─────────────────────────────────────────────────────────────────
// 核心：单段文本编码（封装为 Map，统一 await 调用）
// ─────────────────────────────────────────────────────────────────

/**
 * 直接从字节数组编码（供文件模式使用）。
 * 文件内容本身就是字节，不应先转文本再转回字节，否则二进制会被损坏膨胀。
 *
 * @param {Uint8Array} bytes - 原始字节
 * @param {string} method     - 字节级编码方法名
 * @returns {Promise<string>} 编码结果
 */
export async function encodeBytesDirect(bytes: Uint8Array, method: string): Promise<string> {
    const arr = Array.from(bytes)
    switch (method) {
        case 'base64':
            return bytesToBase64(bytes)
        case 'url':
            return arr.map((b: number) => {
                if ((b >= 0x30 && b <= 0x39) || (b >= 0x41 && b <= 0x5A) ||
                    (b >= 0x61 && b <= 0x7A) || [0x2D, 0x5F, 0x2E, 0x7E].includes(b)) {
                    return String.fromCharCode(b)
                }
                return '%' + b.toString(16).padStart(2, '0').toUpperCase()
            }).join('')
        case 'url_alphanum':
            return arr.map((b: number) => {
                if ((b >= 0x30 && b <= 0x39) || (b >= 0x41 && b <= 0x5A) || (b >= 0x61 && b <= 0x7A)) {
                    return String.fromCharCode(b)
                }
                return '%' + b.toString(16).padStart(2, '0').toUpperCase()
            }).join('')
        case 'binary':
            return arr.map((b: number) => b.toString(2).padStart(8, '0')).join(' ')
        case 'decimal':
            return arr.join(' ')
        case 'hex_0x_continuous':
            return '0x' + arr.map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join('')
        case 'hex_continuous':
            return arr.map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join('')
        case 'hex_0x_space':
            return arr.map((b: number) => '0x' + b.toString(16).padStart(2, '0').toUpperCase()).join(' ')
        case 'hex_space':
            return arr.map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join(' ')
        case 'to_bytes':
            return '{' + arr.join(',') + '}'
        case 'zlib': case 'gzip': case 'deflate': case 'brotli':
            return bytesToBase64(await compressBytes(bytes, method))
        default:
            throw new Error(tt('Enc.Err.MethodNoByteEncode', { method }))
    }
}

/**
 * 对单段文本执行一次编码操作。
 * 内部先将文本按 inEncoding 转为字节，再执行对应方法。
 *
 * @param {string} text      - 原始文本
 * @param {string} method    - 编码方法名
 * @param {string} inEncoding - 输入编码（用于字节级操作）
 * @returns {Promise<string>} 编码结果
 */
export async function encodeSingle(
    text: string,
    method: string,
    inEncoding: string
): Promise<string> {
    if (!text.trim()) return ''

    // 需要字节级操作的方法，先将文本转为目标编码的字节数组
    const needsBytes: string[] = [
        'base64', 'url', 'url_alphanum', 'binary', 'decimal',
        'hex_0x_continuous', 'hex_continuous', 'hex_0x_space', 'hex_space',
        'to_bytes', 'md5_32', 'md5_16', 'sha1', 'sha256',
        'sha384', 'sha512', 'sha3_256', 'sha3_512', 'crc32',
        'zlib', 'gzip', 'deflate', 'brotli',
    ]

    let bytes: Uint8Array | null = null
    if (needsBytes.includes(method)) {
        bytes = await textToBytes(text, inEncoding)
    }

    switch (method) {
        // ── None：什么也不做，原样返回（主要用于纯编码转换场景） ──
        case 'none':
            return text

        // ── Base64 ──
        case 'base64': return bytesToBase64(bytes as any)

        // ── URL 编码（完整，包含字母数字） ──
        case 'url':
            return Array.from(bytes as any).map((b: number) => {
            if ((b >= 0x30 && b <= 0x39) || (b >= 0x41 && b <= 0x5A) ||
                (b >= 0x61 && b <= 0x7A) || [0x2D, 0x5F, 0x2E, 0x7E].includes(b)) {
                return String.fromCharCode(b)
            }
            return '%' + b.toString(16).padStart(2, '0').toUpperCase()
        }).join('')

        // ── URL 编码（只编码非字母数字字符） ──
        case 'url_alphanum':
            return Array.from(bytes as any).map((b: number) => {
            if ((b >= 0x30 && b <= 0x39) || (b >= 0x41 && b <= 0x5A) || (b >= 0x61 && b <= 0x7A)) {
                return String.fromCharCode(b)
            }
            return '%' + b.toString(16).padStart(2, '0').toUpperCase()
        }).join('')

        // ── HTML 实体编码 ──
        case 'html':
            return text.replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;')
                .replace(/"/g,'&quot;').replace(/'/g,'&#39;')

        // ── Unicode 转义 (\uXXXX) ──
        case 'unicode':
            return [...text].map((c: string) => '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0')).join('')

        // ── ANSI USC2 (%uXXXX) ──
        case 'ansi_usc2':
            return [...text].map((c: string) => '%u' + c.charCodeAt(0).toString(16).padStart(4, '0').toUpperCase()).join('')

        // ── 二进制字节串 ──
        case 'binary':
            return Array.from(bytes as any).map((b: number) => b.toString(2).padStart(8, '0')).join(' ')

        // ── 十进制字节串 ──
        case 'decimal':
            return Array.from(bytes as any).join(' ')

        // ── 十六进制（0xE4BDA0...连续形式） ──
        case 'hex_0x_continuous':
            return '0x' + Array.from(bytes as any).map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join('')

        // ── 十六进制（E4BDA0...连续形式） ──
        case 'hex_continuous':
            return Array.from(bytes as any).map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join('')

        // ── 十六进制（0xE4 0xBD 0xA0 空格形式） ──
        case 'hex_0x_space':
            return Array.from(bytes as any).map((b: number) => '0x' + b.toString(16).padStart(2, '0').toUpperCase()).join(' ')

        // ── 十六进制（E4 BD A0 空格形式） ──
        case 'hex_space':
            return Array.from(bytes as any).map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join(' ')

        // ── U编码 16进制数字 (\u6d63) ──
        case 'u_encode_16':
            return [...text].map((c: string) => '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0')).join('')

        // ── U编码 10进制数字 (&#28003;) ──
        case 'u_encode_10':
            return [...text].map((c: string) => '&#' + c.charCodeAt(0) + ';').join('')

        // ── ANSI → Unicode (&#28003 无分号) ──
        case 'ansi_to_unicode':
            return [...text].map((c: string) => '&#' + c.charCodeAt(0)).join('')

        // ── 转大写 ──
        case 'to_uppercase': return text.toUpperCase()

        // ── 转小写 ──
        case 'to_lowercase': return text.toLowerCase()

        // ── 字节集 {65,66,...} ──
        case 'to_bytes':
            return '{' + Array.from(bytes as any).join(',') + '}'

        // ── 时间戳：日期时间 → 10/13位时间戳（纯数字输入则转日期时间） ──
        case 'to_timestamp_10':
            return timeConvert(text, 's')

        case 'to_timestamp_13':
            return timeConvert(text, 'ms')

        // ── 压缩编码（zlib/gzip/deflate/brotli）：
        //    文本 → 输入编码字节 → 压缩 → 结果以 Base64 文本表示（便于展示/复制/解码） ──
        case 'zlib': case 'gzip': case 'deflate': case 'brotli':
            return bytesToBase64(await compressBytes(bytes as any, method))

        // ── 颜色：RGB → #RRGGBB ──
        case 'rgb_to_hex':
            return rgbToHex(text)

        // ── 颜色：#RRGGBB → RGB ──
        case 'hex_to_rgb':
            return hexToRgb(text)

        // ── 证书：PEM → DER（十六进制，自动解析 BEGIN/END 块） ──
        case 'pem_to_der':
            return certDerToHex(certPemToDer(text))

        // ── 证书：DER → PEM（自动识别 PEM 标签，支持十六进制/Base64 输入） ──
        case 'der_to_pem': {
            const der = certInputToDer(text)
            return certDerToPem(der, certDetectLabel(der))
        }

        // ── 证书：PKCS#7 → 提取内嵌 X.509 证书（输出 PEM） ──
        case 'pkcs7_to_x509':
            return certPkcs7ExtractX509(text)

        // ── 哈希算法（统一入口） ──
        case 'md5_32': case 'md5_16': case 'sha1':
        case 'sha256': case 'sha384': case 'sha512':
        case 'sha3_256': case 'sha3_512': case 'crc32':
            return computeHash(method, bytes as any)

        // ── JSON 格式化 ──
        case 'json_format': return jsonFormat(text)

        // ── JS 格式化 ──
        case 'js_format': return jsFormat(text)

        // ── 未知方法，原样返回 ──
        default: return text
    }
}

// ─────────────────────────────────────────────────────────────────
// 核心：单段文本解码
// ─────────────────────────────────────────────────────────────────
/**
 * 将"编码文本"按解码算法还原为原始字节数组（不做字符集解释）。
 *
 * 供"把编码结果解码后以二进制保存到文件"等场景直接使用，
 * 例如 Base64 结果 `xOO6ww==` → 还原出 GB2312 原始字节 `[0xC4, 0xE3, 0xBA, 0xC3]`。
 *
 * 流程：编码文本 → [输入编码转字节] → 解码算法解析 → 原始字节数组
 *
 * @param {string} text       - 编码后的文本
 * @param {string} method     - 解码方法名（仅字节类方法有意义）
 * @param {string} inEncoding - 编码文本→字节时使用的字符集（输入编码）
 * @returns {Promise<Uint8Array>} 还原出的原始字节
 */
export async function decodeToBytes(
    text: string,
    method: string,
    inEncoding: string
): Promise<Uint8Array> {
    if (!text.trim()) return new Uint8Array(0)

    // 先把"编码文本"按输入编码转成字节，再按 Latin-1 还原成逐字节字符串，
    // 保证解析阶段拿到的是原始字节（对 ASCII 格式输入是恒等变换）。
    let inputStr: string = text
    if (BYTE_DECODE_METHODS.includes(method)) {
        inputStr = bytesToLatin1(await textToBytes(text, inEncoding))
    }

    let bytes: number[] = []
    switch (method) {
        // ── Base64（容忍空白字符，如换行/空格分隔的 Base64） ──
        case 'base64':
            bytes = Array.from(base64ToBytes(inputStr.replace(/\s+/g, '')))
            break

        // ── URL 解码（含 + → 空格） ──
        case 'url':
        case 'url_alphanum': {
            for (let i = 0; i < inputStr.length; i++) {
                if (inputStr[i] === '%' && i + 2 < inputStr.length) {
                    bytes.push(parseInt(inputStr.substr(i + 1, 2), 16))
                    i += 2
                } else if (inputStr[i] === '+') {
                    bytes.push(0x20)
                } else {
                    bytes.push(inputStr.charCodeAt(i))
                }
            }
            break
        }

        // ── 二进制字节串 ──
        case 'binary':
            bytes = inputStr.trim().split(/\s+/).map(b => parseInt(b, 2)).filter((n: number) => !isNaN(n))
            break

        // ── 十进制字节串 ──
        case 'decimal':
            bytes = inputStr.trim().split(/\s+/).map(b => parseInt(b, 10)).filter((n: number) => !isNaN(n))
            break

        // ── 十六进制连续（0xE4BDA0...）──
        case 'hex_0x_continuous': {
            const hex = inputStr.replace(/0x/gi, '')
            for (let i = 0; i < hex.length; i += 2) {
                bytes.push(parseInt(hex.substr(i, 2), 16))
            }
            break
        }

        // ── 十六进制连续（E4BDA0...）──
        case 'hex_continuous': {
            for (let i = 0; i < inputStr.length; i += 2) {
                bytes.push(parseInt(inputStr.substr(i, 2), 16))
            }
            break
        }

        // ── 十六进制空格（0xE4 0xBD...）──
        case 'hex_0x_space':
            bytes = inputStr.split(/\s+/).map(h => parseInt(h.replace(/0x/gi, ''), 16)).filter((n: number) => !isNaN(n))
            break

        // ── 十六进制空格（E4 BD...）──
        case 'hex_space':
            bytes = inputStr.split(/\s+/).map(h => parseInt(h, 16)).filter((n: number) => !isNaN(n))
            break

        // ── 字节集 {65,66,...} ──
        case 'to_bytes':
            bytes = inputStr.replace(/[{}]/g, '').split(',')
                .map(b => parseInt(b.trim())).filter((n: number) => !isNaN(n))
            break

        // ── 压缩解码：Base64 还原压缩字节 → 解压成原始字节 ──
        case 'zlib': case 'gzip': case 'deflate': case 'brotli':
            bytes = Array.from(await decompressBytes(
                base64ToBytes(inputStr.replace(/\s+/g, '')),
                method
            ))
            break

        // ── 文本级方法：无字节含义，返回空字节 ──
        default:
            break
    }

    return new Uint8Array(bytes)
}

/**
 * 对单段文本执行一次解码操作。
 *
 * 解码流程（与编码对称）：
 *   1. 把文本框中的“编码文本”按 输入编码(inEncoding) 转成字节
 *      —— 对 Base64/Hex/URL 等 ASCII 格式而言是恒等变换；
 *        对输入里含非 ASCII 原始字符（如未编码中文的 URL）时才起作用；
 *   2. 用解码算法把“编码文本”还原为原始字节数组；
 *   3. 用 输出编码(outEncoding) 把原始字节解释成文本
 *      —— 这是解码能否正确还原中文的关键：
 *        编码时用的是哪个字符集，解码时“输出编码”就要选哪个字符集
 *        （例如编码时输入编码选 GB2312，解码时输出编码选 GB2312 才能还原“你好”）。
 *
 * @param {string} text        - 编码后的文本
 * @param {string} method      - 解码方法名
 * @param {string} inEncoding  - 编码文本→字节时使用的字符集（输入编码）
 * @param {string} outEncoding - 还原出的原始字节→文本时使用的字符集（输出编码）
 * @returns {Promise<string>} 解码结果
 */
export async function decodeSingle(
    text: string,
    method: string,
    inEncoding: string,
    outEncoding: string = inEncoding
): Promise<string> {
    if (!text.trim()) return ''

    // 字节类方法：用 decodeToBytes 还原原始字节后，按输出编码解释成文本
    if (BYTE_DECODE_METHODS.includes(method)) {
        return AutoToDecode(await decodeToBytes(text, method, inEncoding), outEncoding, '')
    }

    switch (method) {
        // ── None：什么也不做，原样返回（主要用于纯编码转换场景） ──
        case 'none':
            return text

        // ── HTML 实体解码（纯文本级，不涉及字节/编码转换） ──
        case 'html':
            return text.replace(/&amp;/g,'&').replace(/&lt;/g,'<').replace(/&gt;/g,'>')
                .replace(/&quot;/g,'"').replace(/&#39;/g,"'")

        // ── Unicode 转义解码 (\uXXXX)（纯文本级） ──
        case 'unicode':
        case 'u_encode_16':
            return text.replace(/\\u([\dA-Fa-f]{4})/g, (_: string, h: string) =>
                String.fromCharCode(parseInt(h, 16))
            )

        // ── ANSI USC2 解码 (%uXXXX)（纯文本级） ──
        case 'ansi_usc2':
            return text.replace(/%u([\dA-Fa-f]{4})/g, (_: string, h: string) =>
                String.fromCharCode(parseInt(h, 16))
            )

        // ── U编码 10进制 (&#28003;) ──
        case 'u_encode_10':
            return text.replace(/&#(\d+);/g, (_: string, d: string) =>
                String.fromCharCode(parseInt(d))
            )

        // ── ANSI to Unicode (&#28003) ──
        case 'ansi_to_unicode':
            return text.replace(/&#(\d+)/g, (_: string, d: string) =>
                String.fromCharCode(parseInt(d))
            )

        // ── 颜色：#RRGGBB → RGB（解码为编码的反向操作） ──
        case 'hex_to_rgb':
            return rgbToHex(text)

        // ── 颜色：RGB → #RRGGBB（解码为编码的反向操作） ──
        case 'rgb_to_hex':
            return hexToRgb(text)

        // ── 证书反向：DER 十六进制 → PEM（自动识别标签） ──
        case 'pem_to_der': {
            const der = certHexToDer(text)
            return certDerToPem(der, certDetectLabel(der))
        }

        // ── 证书反向：PEM → DER 十六进制 ──
        case 'der_to_pem':
            return certDerToHex(certPemToDer(text))

        // ── 证书反向：PKCS#7 无法由 X.509 还原（缺少签名数据），明确报错 ──
        case 'pkcs7_to_x509':
            throw new Error(tt('Enc.Err.Pkcs7NoDecode'))

        // ── 时间戳 10位 → 日期时间 ──
        case 'to_timestamp_10':
            return timeConvert(text, 's')

        // ── 时间戳 13位 → 日期时间 ──
        case 'to_timestamp_13':
            return timeConvert(text, 'ms')

        // ── JSON 压缩（解码时压缩） ──
        case 'json_format': return jsonCompress(text)

        // ── JS 压缩（解码时压缩） ──
        case 'js_format': return jsCompress(text)

        // ── 未知方法，原样返回 ──
        default: return text
    }
}

// ─────────────────────────────────────────────────────────────────
// 高层 API：按行 / 整体 编码 & 解码
// ─────────────────────────────────────────────────────────────────

/**
 * 判断编码/解码的字符集是否可以用前端本地逻辑快速处理。
 *
 * 文件模式默认 `None`，普通文本模式常用 `UTF-8`；
 * 这些编码可以直接用 TextEncoder/TextDecoder 处理，避免逐行 IPC 调用导致大文件卡住。
 *
 * @param {string} encoding
 * @returns {boolean}
 */
function isFastEncodeEncoding(encoding: string): boolean {
  const e = (encoding ?? '').toLowerCase().trim()
  return e === 'none' || e === 'utf-8' || e === 'utf8' || e === 'auto'
}

function isFastDecodeEncoding(encoding: string): boolean {
  const e = (encoding ?? '').toLowerCase().trim()
  return e === 'none' || e === 'utf-8' || e === 'utf8' || e === 'auto'
}

function isFastDecodeOutEncoding(encoding: string): boolean {
  const e = (encoding ?? '').toLowerCase().trim()
  return e === 'none' || e === 'utf-8' || e === 'utf8'
}

/**
 * 本地同步文本转字节。仅支持无需 IPC 的常用编码；其他编码返回 null。
 */
function textToBytesSync(text: string, encoding: string): Uint8Array | null {
  if (!isFastEncodeEncoding(encoding)) return null
  return new TextEncoder().encode(text)
}

/**
 * 本地同步字节转文本。仅支持明确的 UTF-8/None；Auto 等需要检测的编码返回 null。
 */
function bytesToTextSync(bytes: Uint8Array, encoding: string): string | null {
  if (!isFastDecodeOutEncoding(encoding)) return null
  return new TextDecoder('utf-8', { fatal: false }).decode(bytes)
}

/**
 * 必须异步执行的编码方法：
 *   - 压缩类：依赖主进程 node:zlib；
 *   - 哈希类：computeHash 为 Promise 接口。
 */
const ASYNC_ENCODE_METHODS: string[] = [
  'zlib', 'gzip', 'deflate', 'brotli',
  'md5_32', 'md5_16', 'sha1', 'sha256',
  'sha384', 'sha512', 'sha3_256', 'sha3_512', 'crc32',
]

/** 压缩类方法：编码/解码都需要依赖主进程 node:zlib，按行快速路径必须排除。 */
const COMPRESS_METHODS: string[] = ['zlib', 'gzip', 'deflate', 'brotli']

/**
 * 同步执行单行编码。
 * 仅支持输入编码为常见本地编码、且方法不是压缩/哈希时使用。
 */
function encodeSingleSync(text: string, method: string, inEncoding: string): string {
  if (!text.trim()) return ''

  const needsBytes: string[] = [
    'base64', 'url', 'url_alphanum', 'binary', 'decimal',
    'hex_0x_continuous', 'hex_continuous', 'hex_0x_space', 'hex_space',
    'to_bytes',
  ]

  let bytes: Uint8Array | null = null
  if (needsBytes.includes(method)) {
    bytes = textToBytesSync(text, inEncoding)
    if (!bytes) throw new Error(tt('Enc.Err.InEncNotLocal', { enc: inEncoding }))
  }

  switch (method) {
    case 'none':
      return text
    case 'base64':
      return bytesToBase64(bytes as any)
    case 'url':
      return Array.from(bytes as any).map((b: number) => {
        if ((b >= 0x30 && b <= 0x39) || (b >= 0x41 && b <= 0x5A) ||
            (b >= 0x61 && b <= 0x7A) || [0x2D, 0x5F, 0x2E, 0x7E].includes(b)) {
          return String.fromCharCode(b)
        }
        return '%' + b.toString(16).padStart(2, '0').toUpperCase()
      }).join('')
    case 'url_alphanum':
      return Array.from(bytes as any).map((b: number) => {
        if ((b >= 0x30 && b <= 0x39) || (b >= 0x41 && b <= 0x5A) || (b >= 0x61 && b <= 0x7A)) {
          return String.fromCharCode(b)
        }
        return '%' + b.toString(16).padStart(2, '0').toUpperCase()
      }).join('')
    case 'html':
      return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
          .replace(/"/g, '&quot;').replace(/'/g, '&#39;')
    case 'unicode':
      return [...text].map((c: string) => '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0')).join('')
    case 'ansi_usc2':
      return [...text].map((c: string) => '%u' + c.charCodeAt(0).toString(16).padStart(4, '0').toUpperCase()).join('')
    case 'binary':
      return Array.from(bytes as any).map((b: number) => b.toString(2).padStart(8, '0')).join(' ')
    case 'decimal':
      return Array.from(bytes as any).join(' ')
    case 'hex_0x_continuous':
      return '0x' + Array.from(bytes as any).map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join('')
    case 'hex_continuous':
      return Array.from(bytes as any).map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join('')
    case 'hex_0x_space':
      return Array.from(bytes as any).map((b: number) => '0x' + b.toString(16).padStart(2, '0').toUpperCase()).join(' ')
    case 'hex_space':
      return Array.from(bytes as any).map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join(' ')
    case 'u_encode_16':
      return [...text].map((c: string) => '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0')).join('')
    case 'u_encode_10':
      return [...text].map((c: string) => '&#' + c.charCodeAt(0) + ';').join('')
    case 'ansi_to_unicode':
      return [...text].map((c: string) => '&#' + c.charCodeAt(0)).join('')
    case 'to_uppercase':
      return text.toUpperCase()
    case 'to_lowercase':
      return text.toLowerCase()
    case 'to_bytes':
      return '{' + Array.from(bytes as any).join(',') + '}'
    case 'to_timestamp_10':
      return timeConvert(text, 's')
    case 'to_timestamp_13':
      return timeConvert(text, 'ms')
    case 'rgb_to_hex':
      return rgbToHex(text)
    case 'hex_to_rgb':
      return hexToRgb(text)
    case 'pem_to_der':
      return certDerToHex(certPemToDer(text))
    case 'der_to_pem': {
      const der = certInputToDer(text)
      return certDerToPem(der, certDetectLabel(der))
    }
    case 'pkcs7_to_x509':
      return certPkcs7ExtractX509(text)
    case 'json_format':
      return jsonFormat(text)
    case 'js_format':
      return jsFormat(text)
    default:
      throw new Error(tt('Enc.Err.MethodNoLocalEncode', { method }))
  }
}

/**
 * 本地同步执行字节类解码，返回原始字节；不支持时返回 null。
 */
function decodeToBytesSync(text: string, method: string, inEncoding: string): Uint8Array | null {
  if (!text.trim()) return new Uint8Array(0)
  if (!BYTE_DECODE_METHODS.includes(method)) return null

  const encodedBytes = textToBytesSync(text, inEncoding)
  if (!encodedBytes) return null
  const inputStr = bytesToLatin1(encodedBytes)
  let bytes: number[] = []

  switch (method) {
    case 'base64':
      bytes = Array.from(base64ToBytes(inputStr.replace(/\s+/g, '')))
      break
    case 'url':
    case 'url_alphanum': {
      for (let i = 0; i < inputStr.length; i++) {
        if (inputStr[i] === '%' && i + 2 < inputStr.length) {
          bytes.push(parseInt(inputStr.substr(i + 1, 2), 16))
          i += 2
        } else if (inputStr[i] === '+') {
          bytes.push(0x20)
        } else {
          bytes.push(inputStr.charCodeAt(i))
        }
      }
      break
    }
    case 'binary':
      bytes = inputStr.trim().split(/\s+/).map(b => parseInt(b, 2)).filter((n: number) => !isNaN(n))
      break
    case 'decimal':
      bytes = inputStr.trim().split(/\s+/).map(b => parseInt(b, 10)).filter((n: number) => !isNaN(n))
      break
    case 'hex_0x_continuous': {
      const hex = inputStr.replace(/0x/gi, '')
      for (let i = 0; i < hex.length; i += 2) {
        bytes.push(parseInt(hex.substr(i, 2), 16))
      }
      break
    }
    case 'hex_continuous': {
      for (let i = 0; i < inputStr.length; i += 2) {
        bytes.push(parseInt(inputStr.substr(i, 2), 16))
      }
      break
    }
    case 'hex_0x_space':
      bytes = inputStr.split(/\s+/).map(h => parseInt(h.replace(/0x/gi, ''), 16)).filter((n: number) => !isNaN(n))
      break
    case 'hex_space':
      bytes = inputStr.split(/\s+/).map(h => parseInt(h, 16)).filter((n: number) => !isNaN(n))
      break
    case 'to_bytes':
      bytes = inputStr.replace(/[{}]/g, '').split(',')
          .map(b => parseInt(b.trim())).filter((n: number) => !isNaN(n))
      break
    default:
      return null
  }

  return new Uint8Array(bytes)
}

/**
 * 同步执行单行解码。
 * 仅支持输入/输出编码均为常见本地编码、且方法不是压缩类时使用。
 */
function decodeSingleSync(text: string, method: string, inEncoding: string, outEncoding: string): string {
  if (!text.trim()) return ''

  if (BYTE_DECODE_METHODS.includes(method)) {
    const rawBytes = decodeToBytesSync(text, method, inEncoding)
    if (!rawBytes) throw new Error(tt('Enc.Err.MethodNoLocalDecode', { method }))
    const decoded = bytesToTextSync(rawBytes, outEncoding)
    if (decoded === null) throw new Error(tt('Enc.Err.OutEncNotLocal', { enc: outEncoding }))
    return decoded
  }

  switch (method) {
    case 'none':
      return text
    case 'html':
      return text.replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>')
          .replace(/&quot;/g, '"').replace(/&#39;/g, "'")
    case 'unicode':
    case 'u_encode_16':
      return text.replace(/\\u([\dA-Fa-f]{4})/g, (_: string, h: string) =>
          String.fromCharCode(parseInt(h, 16))
      )
    case 'ansi_usc2':
      return text.replace(/%u([\dA-Fa-f]{4})/g, (_: string, h: string) =>
          String.fromCharCode(parseInt(h, 16))
      )
    case 'u_encode_10':
      return text.replace(/&#(\d+);/g, (_: string, d: string) =>
          String.fromCharCode(parseInt(d))
      )
    case 'ansi_to_unicode':
      return text.replace(/&#(\d+)/g, (_: string, d: string) =>
          String.fromCharCode(parseInt(d))
      )
    case 'hex_to_rgb':
      return rgbToHex(text)
    case 'rgb_to_hex':
      return hexToRgb(text)
    case 'pem_to_der': {
      const der = certHexToDer(text)
      return certDerToPem(der, certDetectLabel(der))
    }
    case 'der_to_pem':
      return certDerToHex(certPemToDer(text))
    case 'pkcs7_to_x509':
      throw new Error(tt('Enc.Err.Pkcs7NoDecode'))
    case 'to_timestamp_10':
      return timeConvert(text, 's')
    case 'to_timestamp_13':
      return timeConvert(text, 'ms')
    case 'json_format':
      return jsonCompress(text)
    case 'js_format':
      return jsCompress(text)
    default:
      throw new Error(tt('Enc.Err.MethodNoLocalDecode', { method }))
  }
}

/**
 * 将文本数组的每一行单独编码，空行保留为空行。
 *
 * @param {string[]} lines   - 按行分割后的文本数组
 * @param {string} method
 * @param {string} inEncoding
 * @returns {Promise<string>} 用换行符连接的编码结果
 */
export async function encodeByLine(
    lines: string[],
    method: string,
    inEncoding: string
): Promise<string> {
  // 常见编码 + 非压缩/非哈希方法时，直接本地同步逐行处理，
  // 避免大文件按行处理时每一行都走一次 Electron IPC 导致长时间卡住。
  const canFast = isFastEncodeEncoding(inEncoding) && !ASYNC_ENCODE_METHODS.includes(method)

  if (canFast) {
    const results: string[] = []
    let count = 0
    for (const line of lines) {
      if (!line.trim()) {
        results.push('')
        continue
      }
      try {
        results.push(encodeSingleSync(line, method, inEncoding))
      } catch (e: any) {
        results.push(`[${tt('Enc.Msg.EncodeFailed', { msg: e.message })}]`)
      }
      count++
      if (count % 5000 === 0) {
        // 每处理 5000 行让出一次事件循环，避免大文件按行处理时界面完全失去响应。
        await new Promise(resolve => setTimeout(resolve, 0))
      }
    }
    return results.join('\n')
  }

  const results: string[] = []
  for (const line of lines) {
        if (!line.trim()) { results.push(''); continue }
        try {
            results.push(await encodeSingle(line, method, inEncoding))
        } catch (e: any) {
            results.push(`[${tt('Enc.Msg.EncodeFailed', { msg: e.message })}]`)
        }
    }
    return results.join('\n')
}

/**
 * 将整段文本作为一个整体进行编码。
 *
 * @param {string} text
 * @param {string} method
 * @param {string} inEncoding
 * @returns {Promise<string>}
 */
export async function encodeWhole(
    text: string,
    method: string,
    inEncoding: string
): Promise<string> {
    if (!text.trim()) return ''
    return encodeSingle(text, method, inEncoding)
}

/**
 * 将文本数组的每一行单独解码，空行保留为空行。
 *
 * @param {string[]} lines      - 按行分割后的文本数组
 * @param {string} method       - 解码方法名
 * @param {string} inEncoding   - 输入编码（编码文本→字节）
 * @param {string} outEncoding  - 输出编码（还原出的字节→文本）
 * @returns {Promise<string>}
 */
export async function decodeByLine(
    lines: string[],
    method: string,
    inEncoding: string,
    outEncoding: string = inEncoding
): Promise<string> {
  // 常见输入/输出编码 + 非压缩方法时，本地同步逐行解码，
  // 避免大文件按行解码时每行都走 IPC。
  const canFast = isFastDecodeEncoding(inEncoding)
      && isFastDecodeOutEncoding(outEncoding)
      && !COMPRESS_METHODS.includes(method)

  if (canFast) {
    const results: string[] = []
    let count = 0
    for (const line of lines) {
      if (!line.trim()) {
        results.push('')
        continue
      }
      try {
        results.push(decodeSingleSync(line, method, inEncoding, outEncoding))
      } catch (e: any) {
        results.push(`[${tt('Enc.Msg.DecodeFailed', { msg: e.message })}]`)
      }
      count++
      if (count % 5000 === 0) {
        await new Promise(resolve => setTimeout(resolve, 0))
      }
    }
    return results.join('\n')
  }

  const results: string[] = []
    for (const line of lines) {
        if (!line.trim()) { results.push(''); continue }
        try {
            results.push(await decodeSingle(line, method, inEncoding, outEncoding))
        } catch (e: any) {
            results.push(`[${tt('Enc.Msg.DecodeFailed', { msg: e.message })}]`)
        }
    }
    return results.join('\n')
}

/**
 * 将整段文本作为一个整体进行解码。
 *
 * @param {string} text         - 编码后的文本
 * @param {string} method       - 解码方法名
 * @param {string} inEncoding   - 输入编码（编码文本→字节）
 * @param {string} outEncoding  - 输出编码（还原出的字节→文本）
 * @returns {Promise<string>}
 */
export async function decodeWhole(
    text: string,
    method: string,
    inEncoding: string,
    outEncoding: string = inEncoding
): Promise<string> {
    if (!text.trim()) return ''
    return decodeSingle(text, method, inEncoding, outEncoding)
}

// ─────────────────────────────────────────────────────────────────
// ALL 模式：遍历所有方法，聚合结果（供 UI 展示）
// ─────────────────────────────────────────────────────────────────

/**
 * ALL 模式：对文本尝试所有编码方法，返回聚合后的展示字符串。
 *
 * @param {string} text
 * @param {boolean} byLine   - true=按行处理，false=整体处理
 * @param {string} inEncoding
 * @returns {Promise<string>}
 */
export async function encodeAll(
    text: string,
    byLine: boolean,
    inEncoding: string
): Promise<string> {
    const results: string[] = []
    for (const method of ALL_ENCODE_METHODS) {
        try {
            const raw = byLine
                ? await encodeByLine(text.split('\n'), method, inEncoding)
                : await encodeWhole(text, method, inEncoding)
            const preview = raw.length > 200 ? raw.substring(0, 200) + '...' : raw
            results.push(`【${method}】\n${preview}`)
        } catch (e: any) {
            results.push(`【${method}】\n${tt('Enc.Msg.EncodeFailed', { msg: e.message })}`)
        }
    }
    const header = tt('Enc.Result.AllEncodeHeader', { mode: byLine ? tt('Enc.Msg.ModeByLine') : tt('Enc.Msg.ModeWhole'), enc: inEncoding })
    return header + results.join('\n\n━━━━━━━━━━━━━━━━━━━━\n\n')
}

/**
 * ALL 模式：对文本尝试所有解码方法，返回聚合后的展示字符串。
 *
 * @param {string} text         - 编码后的文本
 * @param {boolean} byLine      - true=按行处理，false=整体处理
 * @param {string} inEncoding   - 输入编码（编码文本→字节）
 * @param {string} outEncoding  - 输出编码（还原出的字节→文本）
 * @returns {Promise<string>}
 */
export async function decodeAll(
    text: string,
    byLine: boolean,
    inEncoding: string,
    outEncoding: string = inEncoding
): Promise<string> {
    const results: string[] = []
    for (const method of ALL_DECODE_METHODS) {
        try {
            const raw = byLine
                ? await decodeByLine(text.split('\n'), method, inEncoding, outEncoding)
                : await decodeWhole(text, method, inEncoding, outEncoding)
            const preview = raw.length > 200 ? raw.substring(0, 200) + '...' : raw
            results.push(`【${method}】\n${preview}`)
        } catch (e: any) {
            results.push(`【${method}】\n${tt('Enc.Msg.DecodeFailed', { msg: e.message })}`)
        }
    }
    const header = tt('Enc.Result.AllDecodeHeader', { mode: byLine ? tt('Enc.Msg.ModeByLine') : tt('Enc.Msg.ModeWhole'), enc: inEncoding, out: outEncoding })
    return header + results.join('\n\n━━━━━━━━━━━━━━━━━━━━\n\n')
}
