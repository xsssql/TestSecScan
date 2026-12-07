/**
 * bruteForce/bruteCrypto.ts —— 爆破 payload 处理用到的哈希（2026-10-05 新增）
 *
 * 为什么不用主进程 `window.api.crypto.createHash`（Electron 侧其实有）：
 *   ① 本目录是**纯逻辑层**，要能在 Node 单测里直接跑（没有 window.api）；
 *   ② OpenSSL 3 起 MD2/MD4 默认不在默认 provider 里，md4/md2 经常算不出来；
 *   ③ 单测要能钉住已知向量（RFC 1319/1320/1321 官方测试值）。
 *
 * 分工：
 *   · MD2 / MD4 / MD5 —— 纯 TS 实现（本文件，同步）；
 *   · SHA-1/256/384/512 —— 优先 WebCrypto（subtle.digest，Node ≥ 19 与 Electron 渲染进程都有），
 *     不可用时回退 Electron 主进程 `window.api.crypto.createHash`（见 brutePayload.ts）。
 */

// ───────────────────────── 工具 ─────────────────────────

/** 字节 → 小写十六进制 */
export function bytesToHex(bytes: Uint8Array): string {
    let s = ''
    for (let i = 0; i < bytes.length; i++) s += bytes[i].toString(16).padStart(2, '0')
    return s
}

/** 字符串 → UTF-8 字节（不依赖 TextEncoder，便于在任意环境同步使用） */
export function strToUtf8Bytes(str: string): Uint8Array {
    const out: number[] = []
    for (let i = 0; i < str.length; i++) {
        let c = str.charCodeAt(i)
        if (c < 0x80) {
            out.push(c)
        } else if (c < 0x800) {
            out.push(0xc0 | (c >> 6), 0x80 | (c & 0x3f))
        } else if (c >= 0xd800 && c <= 0xdbff && i + 1 < str.length) {
            const c2 = str.charCodeAt(i + 1)
            if (c2 >= 0xdc00 && c2 <= 0xdfff) {
                c = 0x10000 + ((c - 0xd800) << 10) + (c2 - 0xdc00)
                i++
                out.push(0xf0 | (c >> 18), 0x80 | ((c >> 12) & 0x3f), 0x80 | ((c >> 6) & 0x3f), 0x80 | (c & 0x3f))
            } else {
                out.push(0xe0 | (c >> 12), 0x80 | ((c >> 6) & 0x3f), 0x80 | (c & 0x3f))
            }
        } else {
            out.push(0xe0 | (c >> 12), 0x80 | ((c >> 6) & 0x3f), 0x80 | (c & 0x3f))
        }
    }
    return new Uint8Array(out)
}

const rol32 = (x: number, n: number): number => ((x << n) | (x >>> (32 - n))) >>> 0

/** 通用的 MD4/MD5 风格填充（小端 64 位长度），返回填充后的字节 */
function padLE(message: Uint8Array): Uint8Array {
    const len = message.length
    const bitLen = len * 8
    const total = (((len + 8) >> 6) + 1) * 64
    const out = new Uint8Array(total)
    out.set(message)
    out[len] = 0x80
    const view = new DataView(out.buffer)
    view.setUint32(total - 8, bitLen >>> 0, true)
    view.setUint32(total - 4, Math.floor(bitLen / 4294967296) >>> 0, true)
    return out
}

// ───────────────────────── MD5 (RFC 1321) ─────────────────────────

const MD5_S: number[] = [
    7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22,
    5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20,
    4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23,
    6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21,
]

const MD5_K: Uint32Array = (() => {
    const k = new Uint32Array(64)
    for (let i = 0; i < 64; i++) k[i] = Math.floor(Math.abs(Math.sin(i + 1)) * 4294967296) >>> 0
    return k
})()

export function md5Bytes(message: Uint8Array): Uint8Array {
    const data = padLE(message)
    const view = new DataView(data.buffer)
    let a0 = 0x67452301, b0 = 0xefcdab89, c0 = 0x98badcfe, d0 = 0x10325476
    const M = new Uint32Array(16)

    for (let off = 0; off < data.length; off += 64) {
        for (let i = 0; i < 16; i++) M[i] = view.getUint32(off + i * 4, true)
        let A = a0, B = b0, C = c0, D = d0
        for (let i = 0; i < 64; i++) {
            let F: number, g: number
            if (i < 16) { F = (B & C) | (~B & D); g = i }
            else if (i < 32) { F = (D & B) | (~D & C); g = (5 * i + 1) % 16 }
            else if (i < 48) { F = B ^ C ^ D; g = (3 * i + 5) % 16 }
            else { F = C ^ (B | ~D); g = (7 * i) % 16 }
            F = (F + A + MD5_K[i] + M[g]) >>> 0
            A = D; D = C; C = B
            B = (B + rol32(F, MD5_S[i])) >>> 0
        }
        a0 = (a0 + A) >>> 0; b0 = (b0 + B) >>> 0; c0 = (c0 + C) >>> 0; d0 = (d0 + D) >>> 0
    }

    const out = new Uint8Array(16)
    const ov = new DataView(out.buffer)
    ov.setUint32(0, a0, true); ov.setUint32(4, b0, true)
    ov.setUint32(8, c0, true); ov.setUint32(12, d0, true)
    return out
}

// ───────────────────────── MD4 (RFC 1320) ─────────────────────────

export function md4Bytes(message: Uint8Array): Uint8Array {
    const data = padLE(message)
    const view = new DataView(data.buffer)
    let a0 = 0x67452301, b0 = 0xefcdab89, c0 = 0x98badcfe, d0 = 0x10325476
    const X = new Uint32Array(16)

    // [索引, 位移] 顺序表：round1/2/3 与 RFC 1320 一致
    const R1 = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15]
    const S1 = [3, 7, 11, 19]
    const R2 = [0, 4, 8, 12, 1, 5, 9, 13, 2, 6, 10, 14, 3, 7, 11, 15]
    const S2 = [3, 5, 9, 13]
    const R3 = [0, 8, 4, 12, 2, 10, 6, 14, 1, 9, 5, 13, 3, 11, 7, 15]
    const S3 = [3, 9, 11, 15]

    for (let off = 0; off < data.length; off += 64) {
        for (let i = 0; i < 16; i++) X[i] = view.getUint32(off + i * 4, true)
        let A = a0, B = b0, C = c0, D = d0

        for (let i = 0; i < 16; i++) {
            const k = R1[i], s = S1[i % 4]
            const F = ((B & C) | (~B & D)) >>> 0
            const t = (A + F + X[k]) >>> 0
            A = D; D = C; C = B; B = rol32(t, s)
        }
        for (let i = 0; i < 16; i++) {
            const k = R2[i], s = S2[i % 4]
            const G = ((B & C) | (B & D) | (C & D)) >>> 0
            const t = (A + G + X[k] + 0x5a827999) >>> 0
            A = D; D = C; C = B; B = rol32(t, s)
        }
        for (let i = 0; i < 16; i++) {
            const k = R3[i], s = S3[i % 4]
            const H = (B ^ C ^ D) >>> 0
            const t = (A + H + X[k] + 0x6ed9eba1) >>> 0
            A = D; D = C; C = B; B = rol32(t, s)
        }

        a0 = (a0 + A) >>> 0; b0 = (b0 + B) >>> 0; c0 = (c0 + C) >>> 0; d0 = (d0 + D) >>> 0
    }

    const out = new Uint8Array(16)
    const ov = new DataView(out.buffer)
    ov.setUint32(0, a0, true); ov.setUint32(4, b0, true)
    ov.setUint32(8, c0, true); ov.setUint32(12, d0, true)
    return out
}

// ───────────────────────── MD2 (RFC 1319) ─────────────────────────

/** RFC 1319 的 PI_SUBST 置换表 */
const MD2_S: number[] = [
    41, 46, 67, 201, 162, 216, 124, 1, 61, 54, 84, 161, 236, 240, 6, 19,
    98, 167, 5, 243, 192, 199, 115, 140, 152, 147, 43, 217, 188, 76, 130, 202,
    30, 155, 87, 60, 253, 212, 224, 22, 103, 66, 111, 24, 138, 23, 229, 18,
    190, 78, 196, 214, 218, 158, 222, 73, 160, 251, 245, 142, 187, 47, 238, 122,
    169, 104, 121, 145, 21, 178, 7, 63, 148, 194, 16, 137, 11, 34, 95, 33,
    128, 127, 93, 154, 90, 144, 50, 39, 53, 62, 204, 231, 191, 247, 151, 3,
    255, 25, 48, 179, 72, 165, 181, 209, 215, 94, 146, 42, 172, 86, 170, 198,
    79, 184, 56, 210, 150, 164, 125, 182, 118, 252, 107, 226, 156, 116, 4, 241,
    69, 157, 112, 89, 100, 113, 135, 32, 134, 91, 207, 101, 230, 45, 168, 2,
    27, 96, 37, 173, 174, 176, 185, 246, 28, 70, 97, 105, 52, 64, 126, 15,
    85, 71, 163, 35, 221, 81, 175, 58, 195, 92, 249, 206, 186, 197, 234, 38,
    44, 83, 13, 110, 133, 40, 132, 9, 211, 223, 205, 244, 65, 129, 77, 82,
    106, 220, 55, 200, 108, 193, 171, 250, 36, 225, 123, 8, 12, 189, 177, 74,
    120, 136, 149, 139, 227, 99, 232, 109, 233, 203, 213, 254, 59, 0, 29, 57,
    242, 239, 183, 14, 102, 88, 208, 228, 166, 119, 114, 248, 235, 117, 75, 10,
    49, 68, 80, 180, 143, 237, 31, 26, 219, 153, 141, 51, 159, 17, 131, 20,
]

export function md2Bytes(message: Uint8Array): Uint8Array {
    const len = message.length
    const padLen = 16 - (len % 16)
    const data = new Uint8Array(len + padLen + 16)
    data.set(message)
    for (let i = 0; i < padLen; i++) data[len + i] = padLen

    // 校验和块
    const checksum = new Uint8Array(16)
    let L = 0
    for (let i = 0; i < len + padLen; i += 16) {
        for (let j = 0; j < 16; j++) {
            checksum[j] = checksum[j] ^ MD2_S[data[i + j] ^ L]
            L = checksum[j]
        }
    }
    data.set(checksum, len + padLen)

    // 摘要
    const X = new Uint8Array(48)
    for (let i = 0; i < data.length; i += 16) {
        for (let j = 0; j < 16; j++) {
            X[16 + j] = data[i + j]
            X[32 + j] = X[16 + j] ^ X[j]
        }
        let t = 0
        for (let j = 0; j < 18; j++) {
            for (let k = 0; k < 48; k++) {
                X[k] = X[k] ^ MD2_S[t]
                t = X[k]
            }
            t = (t + j) & 0xff
        }
    }
    return X.slice(0, 16)
}

// ───────────────────────── SHA 系列（WebCrypto） ─────────────────────────

/** WebCrypto 能否用（Node ≥ 19 / Electron 渲染进程安全上下文均可） */
export function subtleAvailable(): boolean {
    return !!(globalThis as any).crypto?.subtle?.digest
}

/** 用 WebCrypto 计算 SHA 系列，返回小写十六进制；不可用时返回 null 交给上层回退 */
export async function shaHexViaSubtle(algorithm: 'SHA-1' | 'SHA-256' | 'SHA-384' | 'SHA-512', message: Uint8Array): Promise<string | null> {
    const subtle = (globalThis as any).crypto?.subtle
    if (!subtle?.digest) return null
    // 复制一份：某些实现要求 ArrayBuffer 且不接受视图切片带来的共享缓冲
    const buf = await subtle.digest(algorithm, message.slice().buffer)
    return bytesToHex(new Uint8Array(buf))
}

// ───────────────────────── 统一入口 ─────────────────────────

/** 纯 TS 可算的三种（同步），其余返回 null */
export function compactHashHex(kind: string, text: string): string | null {
    const bytes = strToUtf8Bytes(text)
    if (kind === 'md5') return bytesToHex(md5Bytes(bytes))
    if (kind === 'md4') return bytesToHex(md4Bytes(bytes))
    if (kind === 'md2') return bytesToHex(md2Bytes(bytes))
    return null
}
