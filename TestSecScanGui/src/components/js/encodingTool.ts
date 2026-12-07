/**
 * @file encodingTool.ts
 * @description 编码工具函数模块 - 封装与 Electron 主进程的编码 IPC 通信
 *
 * 所有函数都依赖 window.api 暴露的 Electron preload 接口：
 *   - window.api?.decode(bytes, encoding, header)  → { type, data }
 *   - window.api?.encode(input, encoding, header)  → { type, data }
 *   - window.api?.DetectEncoding(header, bytes)    → string
 *   - window.api?.getEncodingType(excludes)        → EncodingGroup[]
 */

/*
declare global {
    interface Window {
        api?: {
            decode: (bytes: Uint8Array | Buffer | number[], encoding: string, header?: string) => Promise<{ type: string; data: any }>
        encode: (input: string | Uint8Array | Buffer, encoding: string, header?: string) => Promise<{ type: string; data: any }>
        DetectEncoding: (header: string, bytes: Uint8Array | Buffer) => Promise<string>
            getEncodingType: (excludes: string[]) => Promise<EncodingGroup[]>
    }
    }
}
*/

export interface EncodingGroup {
    group: string
    types: string[]
}

// ─────────────────────────────────────────────────────────────────
// 1. AutoToDecode — 将任意编码的字节流解码为 UTF-8 字符串
// ─────────────────────────────────────────────────────────────────

/**
 * 将字节流按指定编码解码为 JavaScript 字符串（内部统一为 UTF-8）。
 *
 * @param {Uint8Array|Buffer|number[]} rawBytes - 要解码的原始字节数据
 * @param {string} encoding  - 源编码，如 'GBK'、'Auto'、'UTF-8' 等
 * @param {string} [header]  - HTTP/文件头（可选），用于辅助自动检测编码
 * @returns {Promise<string>} 解码后的 UTF-8 字符串
 *
 * @example
 * const text = await AutoToDecode(gbkBytes, 'GBK', '')
 * // → '你好世界'
 */
export async function AutoToDecode(
    rawBytes: Uint8Array | Buffer | number[],
    encoding: string,
    header: string = ''
): Promise<string> {
    if (!rawBytes || rawBytes.length === 0) return ''

    // 守卫 window：单测（Node）环境没有主进程编码服务，直接按 UTF-8 解码兜底
    const api: any = (typeof window !== 'undefined') ? (window as any).api : undefined
    if (!api?.decode) return new TextDecoder('utf-8').decode(rawBytes)

    const result = await api.decode(rawBytes, encoding, header)
    if (!result) return ''

    // 主进程返回 bytes 类型时（如 None/Uint8Array 模式），用 UTF-8 兜底解码
    if (result.type === 'bytes') {
        return new TextDecoder('utf-8').decode(result.data)
    }

    return result.data ?? ''
}

// ─────────────────────────────────────────────────────────────────
// 2. AutoToEncode — 将 UTF-8 字符串编码为目标编码的字节流
// ─────────────────────────────────────────────────────────────────

/**
 * 将字符串（或字节流）按目标编码转换为 Uint8Array 字节数组。
 * 常用于将用户输入的 UTF-8 文本转为 GBK、Big5 等编码后写入文件。
 *
 * @param {string|Uint8Array|Buffer} input - 要编码的数据（字符串或字节流）
 * @param {string} encoding  - 目标编码，如 'GBK'、'UTF-8' 等
 * @param {string} [header]  - HTTP/文件头（可选）
 * @returns {Promise<Uint8Array>} 编码后的字节数组
 *
 * @example
 * const bytes = await AutoToEncode('你好', 'GBK', '')
 * // → Uint8Array [0xC4, 0xE3, 0xBA, 0xC3]
 */
export async function AutoToEncode(
    input: string | Uint8Array | Buffer,
    encoding: string,
    header: string = ''
): Promise<Uint8Array> {
    if (!input) return new Uint8Array(0)

    const result = await window.api?.encode(input, encoding, header)
    if (!result) return new Uint8Array(0)

    // 主进程返回 text 类型时（异常兜底），将文本编码为 UTF-8 字节
    if (result.type === 'text') {
        return new TextEncoder().encode(result.data)
    }

    // 返回的 data 可能是 Buffer（主进程），在渲染进程中表现为 Uint8Array
    return result.data instanceof Uint8Array
        ? result.data
        : new Uint8Array(result.data)
}

// ─────────────────────────────────────────────────────────────────
// 3. DetectEncoding — 自动识别字节流的字符编码
// ─────────────────────────────────────────────────────────────────

/**
 * 识别字节流的字符编码。
 *
 * @param {string} header    - HTTP/文件协议头字符串（可传空字符串）
 * @param {Uint8Array|Buffer} rawBytes - 要识别的字节数据（建议传前 64KB）
 * @returns {Promise<string>} 识别到的编码名称，如 'UTF-8'、'GBK'、'Shift_JIS' 等
 *
 * @example
 * const enc = await DetectEncoding('', fileBytes)
 * // → 'GBK'
 */
export async function DetectEncoding(
    header: string,
    rawBytes: Uint8Array | Buffer
): Promise<string> {
    if (!rawBytes || rawBytes.length === 0) return 'UTF-8'
    return await window.api?.DetectEncoding(header, rawBytes) ?? 'UTF-8'
}

// ─────────────────────────────────────────────────────────────────
// 4. getEncodingType — 获取支持的编码类型列表（带分组）
// ─────────────────────────────────────────────────────────────────

/**
 * 获取所有支持的编码类型，以分组形式返回，可按需排除某些选项。
 *
 * @param {string[]} [excludes=[]] - 要从列表中排除的编码名或分组名，如 ['Auto']
 * @returns {Promise<EncodingGroup[]>} 编码分组数组
 *
 * @example
 * const groups = await getEncodingType(['Auto'])
 * // → [{ group: 'Special', types: ['None', 'UTF-8', ...] }, ...]
 */
export async function getEncodingType(
    excludes: string[] = []
): Promise<EncodingGroup[]> {
    return await window.api?.getEncodingType(excludes) ?? []
}

// ─────────────────────────────────────────────────────────────────
// 5. 辅助工具：字节 ↔ Base64 互转（纯浏览器端，无需 IPC）
// ─────────────────────────────────────────────────────────────────

/**
 * 将 Uint8Array 字节数组编码为 Base64 字符串。
 *
 * @param {Uint8Array} bytes
 * @returns {string} Base64 字符串
 */
export function bytesToBase64(bytes: Uint8Array): string {
    let binary = ''
    for (let i = 0; i < bytes.length; i++) {
        binary += String.fromCharCode(bytes[i])
    }
    return btoa(binary)
}

/**
 * 将 Base64 字符串解码为 Uint8Array 字节数组。
 *
 * @param {string} base64
 * @returns {Uint8Array}
 */
export function base64ToBytes(base64: string): Uint8Array {
    const binary = atob(base64)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) {
        bytes[i] = binary.charCodeAt(i)
    }
    return bytes
}

// ─────────────────────────────────────────────────────────────────
// 6. 哈希计算（纯浏览器端 Web Crypto API）
// ─────────────────────────────────────────────────────────────────

/**
 * 使用 Web Crypto API 计算字节数组的 SHA 系列哈希值。
 * 支持算法：SHA-1 / SHA-256 / SHA-384 / SHA-512
 *
 * @param {Uint8Array} bytes
 * @param {'SHA-1'|'SHA-256'|'SHA-384'|'SHA-512'} algorithm
 * @returns {Promise<string>} 十六进制小写哈希字符串
 */
export async function calculateSHA(
    bytes: Uint8Array,
    algorithm: 'SHA-1' | 'SHA-256' | 'SHA-384' | 'SHA-512'
): Promise<string> {
    try {
        const hashBuffer = await crypto.subtle.digest(algorithm, bytes)
        return Array.from(new Uint8Array(hashBuffer))
            .map(b => b.toString(16).padStart(2, '0'))
            .join('')
    } catch (e) {
        console.error(`[Hash] ${algorithm} 计算失败:`, e)
        return '计算失败'
    }
}

/**
 * 纯 JS 实现的 MD5 算法（不依赖任何外部库）。
 *
 * @param {Uint8Array} bytes - 要计算的字节数组
 * @returns {string} 32位十六进制 MD5 字符串
 */
export function md5(bytes: Uint8Array): string {
    // ─── 辅助函数 ───
    const rotL = (n: number, s: number): number => (n << s) | (n >>> (32 - s))
    const addU = (x: number, y: number): number => {
        const lsw = (x & 0xFFFF) + (y & 0xFFFF)
        return (((x >> 16) + (y >> 16) + (lsw >> 16)) << 16) | (lsw & 0xFFFF)
    }

    // ─── 四个辅助函数 ───
    const F = (x: number, y: number, z: number): number => (x & y) | (~x & z)
    const G = (x: number, y: number, z: number): number => (x & z) | (y & ~z)
    const H = (x: number, y: number, z: number): number => x ^ y ^ z
    const I = (x: number, y: number, z: number): number => y ^ (x | ~z)

    const makeOp = (fn: Function) => (a: number, b: number, c: number, d: number, x: number, s: number, ac: number): number => {
        a = addU(a, addU(addU(fn(b, c, d), x), ac))
        return addU(rotL(a, s), b)
    }
    const FF = makeOp(F), GG = makeOp(G), HH = makeOp(H), II = makeOp(I)

    // ─── 字节数组 → 字词数组 ───
    const x: number[] = []
    for (let i = 0; i < bytes.length; i++) {
        x[i >> 2] = (x[i >> 2] || 0) | (bytes[i] << ((i % 4) * 8))
    }
    const len: number = bytes.length * 8
    x[len >> 5] = (x[len >> 5] || 0) | (0x80 << (len % 32))
    x[(((len + 64) >>> 9) << 4) + 14] = len

    let a: number = 0x67452301, b: number = 0xEFCDAB89, c: number = 0x98BADCFE, d: number = 0x10325476

    for (let i = 0; i < x.length; i += 16) {
        const oa: number = a, ob: number = b, oc: number = c, od: number = d

        a = FF(a, b, c, d, x[i + 0], 7, 0xD76AA478); d = FF(d, a, b, c, x[i + 1], 12, 0xE8C7B756)
        c = FF(c, d, a, b, x[i + 2], 17, 0x242070DB); b = FF(b, c, d, a, x[i + 3], 22, 0xC1BDCEEE)
        a = FF(a, b, c, d, x[i + 4], 7, 0xF57C0FAF); d = FF(d, a, b, c, x[i + 5], 12, 0x4787C62A)
        c = FF(c, d, a, b, x[i + 6], 17, 0xA8304613); b = FF(b, c, d, a, x[i + 7], 22, 0xFD469501)
        a = FF(a, b, c, d, x[i + 8], 7, 0x698098D8); d = FF(d, a, b, c, x[i + 9], 12, 0x8B44F7AF)
        c = FF(c, d, a, b, x[i + 10], 17, 0xFFFF5BB1); b = FF(b, c, d, a, x[i + 11], 22, 0x895CD7BE)
        a = FF(a, b, c, d, x[i + 12], 7, 0x6B901122); d = FF(d, a, b, c, x[i + 13], 12, 0xFD987193)
        c = FF(c, d, a, b, x[i + 14], 17, 0xA679438E); b = FF(b, c, d, a, x[i + 15], 22, 0x49B40821)

        a = GG(a, b, c, d, x[i + 1], 5, 0xF61E2562); d = GG(d, a, b, c, x[i + 6], 9, 0xC040B340)
        c = GG(c, d, a, b, x[i + 11], 14, 0x265E5A51); b = GG(b, c, d, a, x[i + 0], 20, 0xE9B6C7AA)
        a = GG(a, b, c, d, x[i + 5], 5, 0xD62F105D); d = GG(d, a, b, c, x[i + 10], 9, 0x02441453)
        c = GG(c, d, a, b, x[i + 15], 14, 0xD8A1E681); b = GG(b, c, d, a, x[i + 4], 20, 0xE7D3FBC8)
        a = GG(a, b, c, d, x[i + 9], 5, 0x21E1CDE6); d = GG(d, a, b, c, x[i + 14], 9, 0xC33707D6)
        c = GG(c, d, a, b, x[i + 3], 14, 0xF4D50D87); b = GG(b, c, d, a, x[i + 8], 20, 0x455A14ED)
        a = GG(a, b, c, d, x[i + 13], 5, 0xA9E3E905); d = GG(d, a, b, c, x[i + 2], 9, 0xFCEFA3F8)
        c = GG(c, d, a, b, x[i + 7], 14, 0x676F02D9); b = GG(b, c, d, a, x[i + 12], 20, 0x8D2A4C8A)

        a = HH(a, b, c, d, x[i + 5], 4, 0xFFFA3942); d = HH(d, a, b, c, x[i + 8], 11, 0x8771F681)
        c = HH(c, d, a, b, x[i + 11], 16, 0x6D9D6122); b = HH(b, c, d, a, x[i + 14], 23, 0xFDE5380C)
        a = HH(a, b, c, d, x[i + 1], 4, 0xA4BEEA44); d = HH(d, a, b, c, x[i + 4], 11, 0x4BDECFA9)
        c = HH(c, d, a, b, x[i + 7], 16, 0xF6BB4B60); b = HH(b, c, d, a, x[i + 10], 23, 0xBEBFBC70)
        a = HH(a, b, c, d, x[i + 13], 4, 0x289B7EC6); d = HH(d, a, b, c, x[i + 0], 11, 0xEAA127FA)
        c = HH(c, d, a, b, x[i + 3], 16, 0xD4EF3085); b = HH(b, c, d, a, x[i + 6], 23, 0x04881D05)
        a = HH(a, b, c, d, x[i + 9], 4, 0xD9D4D039); d = HH(d, a, b, c, x[i + 12], 11, 0xE6DB99E5)
        c = HH(c, d, a, b, x[i + 15], 16, 0x1FA27CF8); b = HH(b, c, d, a, x[i + 2], 23, 0xC4AC5665)

        a = II(a, b, c, d, x[i + 0], 6, 0xF4292244); d = II(d, a, b, c, x[i + 7], 10, 0x432AFF97)
        c = II(c, d, a, b, x[i + 14], 15, 0xAB9423A7); b = II(b, c, d, a, x[i + 5], 21, 0xFC93A039)
        a = II(a, b, c, d, x[i + 12], 6, 0x655B59C3); d = II(d, a, b, c, x[i + 3], 10, 0x8F0CCC92)
        c = II(c, d, a, b, x[i + 10], 15, 0xFFEFF47D); b = II(b, c, d, a, x[i + 1], 21, 0x85845DD1)
        a = II(a, b, c, d, x[i + 8], 6, 0x6FA87E4F); d = II(d, a, b, c, x[i + 15], 10, 0xFE2CE6E0)
        c = II(c, d, a, b, x[i + 6], 15, 0xA3014314); b = II(b, c, d, a, x[i + 13], 21, 0x4E0811A1)
        a = II(a, b, c, d, x[i + 4], 6, 0xF7537E82); d = II(d, a, b, c, x[i + 11], 10, 0xBD3AF235)
        c = II(c, d, a, b, x[i + 2], 15, 0x2AD7D2BB); b = II(b, c, d, a, x[i + 9], 21, 0xEB86D391)

        a = addU(a, oa); b = addU(b, ob); c = addU(c, oc); d = addU(d, od)
    }

    const toHex = (n: number): string =>
        Array.from({ length: 4 }, (_, i) =>
            ((n >> (i * 8)) & 0xFF).toString(16).padStart(2, '0')
        ).join('')

    return toHex(a) + toHex(b) + toHex(c) + toHex(d)
}

/**
 * CRC32 校验和计算。
 *
 * @param {Uint8Array} bytes
 * @returns {string} 8位十六进制 CRC32 字符串（小写）
 */
export function crc32(bytes: Uint8Array): string {
    // 生成 CRC32 查找表（标准多项式 0xEDB88320）
    const table: number[] = Array.from({ length: 256 }, (_, n) => {
        let c: number = n
        for (let k = 0; k < 8; k++) {
            c = c & 1 ? 0xEDB88320 ^ (c >>> 1) : c >>> 1
        }
        return c
    })

    let crc: number = 0xFFFFFFFF
    for (let i = 0; i < bytes.length; i++) {
        crc = (crc >>> 8) ^ table[(crc ^ bytes[i]) & 0xFF]
    }
    return ((crc ^ 0xFFFFFFFF) >>> 0).toString(16).padStart(8, '0')
}

// ── SHA3（Keccak）纯 JS 实现（当运行时 OpenSSL 不支持 sha3 时兜底） ──
const KECCAK_RC: bigint[] = [
    0x0000000000000001n, 0x0000000000008082n, 0x800000000000808an, 0x8000000080008000n,
    0x000000000000808bn, 0x0000000080000001n, 0x8000000080008081n, 0x8000000000008009n,
    0x000000000000008an, 0x0000000000000088n, 0x0000000080008009n, 0x000000008000000an,
    0x000000008000808bn, 0x800000000000008bn, 0x8000000000008089n, 0x8000000000008003n,
    0x8000000000008002n, 0x8000000000000080n, 0x000000000000800an, 0x800000008000000an,
    0x8000000080008081n, 0x8000000000008080n, 0x0000000080000001n, 0x8000000080008008n,
]

const KECCAK_ROT: number[] = [
    0, 1, 62, 28, 27,
    36, 44, 6, 55, 20,
    3, 10, 43, 25, 39,
    41, 45, 15, 21, 8,
    18, 2, 61, 56, 14,
]

const MASK64 = 0xffffffffffffffffn

function keccakRotl(x: bigint, n: number): bigint {
    return ((x << BigInt(n)) | (x >> BigInt(64 - n))) & MASK64
}

/** Keccak-f[1600] 轮置换 */
function keccakF(state: bigint[]): void {
    for (let round = 0; round < 24; round++) {
        // θ
        const c: bigint[] = new Array(5)
        for (let x = 0; x < 5; x++) {
            c[x] = state[x] ^ state[x + 5] ^ state[x + 10] ^ state[x + 15] ^ state[x + 20]
        }
        for (let x = 0; x < 5; x++) {
            const d = c[(x + 4) % 5] ^ keccakRotl(c[(x + 1) % 5], 1)
            for (let y = 0; y < 5; y++) state[x + 5 * y] ^= d
        }
        // ρ + π
        const b: bigint[] = new Array(25).fill(0n)
        for (let x = 0; x < 5; x++) {
            for (let y = 0; y < 5; y++) {
                b[y + 5 * ((2 * x + 3 * y) % 5)] = keccakRotl(state[x + 5 * y], KECCAK_ROT[x + 5 * y])
            }
        }
        // χ
        for (let x = 0; x < 5; x++) {
            for (let y = 0; y < 5; y++) {
                state[x + 5 * y] = b[x + 5 * y] ^ ((~b[(x + 1) % 5 + 5 * y]) & b[(x + 2) % 5 + 5 * y])
            }
        }
        // ι
        state[0] ^= KECCAK_RC[round]
    }
}

/**
 * Keccak 海绵函数（SHA3：domain=0x06）。
 * @param bytes 输入字节
 * @param rate  速率（字节）
 * @param outLen 输出长度（字节）
 */
function keccak(bytes: Uint8Array, rate: number, outLen: number): Uint8Array {
    // 多速率填充：数据 + 0x06 + 0x00... + 0x80
    const padded = new Uint8Array(((bytes.length + 1 + rate - 1) / rate | 0) * rate)
    padded.set(bytes, 0)
    padded[bytes.length] = 0x06
    padded[padded.length - 1] |= 0x80

    const state: bigint[] = new Array(25).fill(0n)
    const laneBytes = rate / 8 // 每 lane 字节数（rate 必须为 8 的倍数）

    // 吸收
    for (let off = 0; off < padded.length; off += rate) {
        for (let i = 0; i < laneBytes; i++) {
            let lane = 0n
            for (let j = 0; j < 8; j++) {
                lane |= BigInt(padded[off + i * 8 + j]) << BigInt(8 * j)
            }
            state[i] ^= lane
        }
        keccakF(state)
    }

    // 挤压
    const out = new Uint8Array(outLen)
    let outOff = 0
    while (outOff < outLen) {
        for (let i = 0; i < laneBytes && outOff < outLen; i++) {
            let lane = state[i]
            for (let j = 0; j < 8 && outOff < outLen; j++) {
                out[outOff++] = Number(lane & 0xffn)
                lane >>= 8n
            }
        }
        if (outOff < outLen) keccakF(state)
    }
    return out
}

function toHexLower(bytes: Uint8Array): string {
    return Array.from(bytes).map((b) => b.toString(16).padStart(2, '0')).join('')
}

// SHA3 纯 JS 实现速度较慢，限制输入大小避免大文件导致界面卡死
export const SHA3_MAX_BYTES = 1024 * 1024 // 1MB

/** SHA3-256 */
export function sha3_256(bytes: Uint8Array): string {
    return toHexLower(keccak(bytes, 136, 32))
}

/** SHA3-512 */
export function sha3_512(bytes: Uint8Array): string {
    return toHexLower(keccak(bytes, 72, 64))
}

/**
 * 统一哈希计算入口，根据方法名分发到对应的哈希函数。
 *
 * @param {string} method - 方法名：'md5_32'|'md5_16'|'sha1'|'sha256'|'sha384'|'sha512'|'sha3_256'|'sha3_512'|'crc32'
 * @param {Uint8Array} bytes
 * @returns {Promise<string>} 十六进制哈希字符串
 */
export async function computeHash(method: string, bytes: Uint8Array): Promise<string> {
    switch (method) {
        case 'crc32':   return crc32(bytes)
        case 'md5_32':  return md5(bytes)
        case 'md5_16':  return md5(bytes).substring(8, 24)
        case 'sha1':    return calculateSHA(bytes, 'SHA-1')
        case 'sha256':  return calculateSHA(bytes, 'SHA-256')
        case 'sha384':  return calculateSHA(bytes, 'SHA-384')
        case 'sha512':  return calculateSHA(bytes, 'SHA-512')
        case 'sha3_256':
            if (bytes.length > SHA3_MAX_BYTES) return 'SHA3 纯 JS 计算较慢，暂不支持超过 1MB 的数据'
            return sha3_256(bytes)
        case 'sha3_512':
            if (bytes.length > SHA3_MAX_BYTES) return 'SHA3 纯 JS 计算较慢，暂不支持超过 1MB 的数据'
            return sha3_512(bytes)
        default:
            return '不支持的算法'
    }
}

// ─────────────────────────────────────────────────────────────────
// 7. 显示格式转换
// ─────────────────────────────────────────────────────────────────

/**
 * 将文本按指定的显示格式转换（UTF-8 字节视角）。
 *
 * @param {string} text - 要转换的文本
 * @param {'text'|'hex'|'binary'|'bytes'} format - 目标显示格式
 * @returns {string}
 *
 * @example
 * convertDisplayFormat('AB', 'hex')   // → '41 42'
 * convertDisplayFormat('AB', 'bytes') // → '{65,66}'
 */
export function convertDisplayFormat(text: string, format: 'text' | 'hex' | 'binary' | 'bytes'): string {
    if (!text || format === 'text') return text
    try {
        const bytes: Uint8Array = new TextEncoder().encode(text)
        switch (format) {
            case 'hex':
                return Array.from(bytes).map(b => b.toString(16).padStart(2, '0').toUpperCase()).join(' ')
            case 'binary':
                return Array.from(bytes).map(b => b.toString(2).padStart(8, '0')).join(' ')
            case 'bytes':
                return '{' + Array.from(bytes).join(',') + '}'
            default:
                return text
        }
    } catch {
        return text
    }
}

// ─────────────────────────────────────────────────────────────────
// 8. 格式化工具
// ─────────────────────────────────────────────────────────────────

/**
 * 格式化文件大小为易读字符串。
 *
 * @param {number} bytes
 * @returns {string} 如 '1.23 MB'
 */
export function formatFileSize(bytes: number): string {
    if (!bytes || bytes === 0) return '0 B'
    const units: string[] = ['B', 'KB', 'MB', 'GB', 'TB']
    const i: number = Math.floor(Math.log(bytes) / Math.log(1024))
    return (bytes / Math.pow(1024, i)).toFixed(2) + ' ' + units[i]
}

/**
 * 格式化日期时间为中文本地化字符串。
 *
 * @param {Date|string|number} date
 * @returns {string} 如 '2024-01-01 12:00:00'
 */
export function formatDateTime(date: Date | string | number): string {
    if (!date) return ''
    return new Date(date).toLocaleString('zh-CN', {
        year: 'numeric', month: '2-digit', day: '2-digit',
        hour: '2-digit', minute: '2-digit', second: '2-digit',
        hour12: false
    })
}

/**
 * 判断给定的方法名是否属于哈希类算法（单向，只有编码，没有解码）。
 *
 * @param {string} method
 * @returns {boolean}
 */
export function isHashMethod(method: string): boolean {
    return ['md5_32', 'md5_16', 'sha1', 'sha256', 'sha384', 'sha512', 'sha3_256', 'sha3_512', 'crc32'].includes(method)
}
