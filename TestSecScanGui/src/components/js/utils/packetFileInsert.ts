/*文件名:packetFileInsert.ts
 * 拦截数据包「在光标处插入文件」的编码识别与字节拼接纯逻辑(2026-09-29)
 *
 * 需求：报文编辑器右键「在光标处插入文件」时，直接从文件导入文件数据——
 * 文件必须先识别编码，避免 GBK/UTF-8 文本被按错误编码读入后字符损坏、
 * 二进制文件(图片/压缩流)被按文本解码后字节损坏。
 *
 * 识别顺序(宁缺毋滥，与 packetCharset.ts 的口径一致)：
 *   1. BOM —— UTF-8 / UTF-16LE / UTF-16BE 无歧义，直接确定；
 *   2. UTF-8 严格校验(fatal) —— 合法 UTF-8 几乎不可能是别的编码，校验通过即定 UTF-8；
 *   3. 主进程 DetectEncoding 探测结果(调用方传入) —— latin1/ISO-8859-1 属 chardet
 *      "无信息"猜测(与 packetCharset.resolvePacketCharset 同规则)，不采用；
 *   4. 兜底 UTF-8(非 fatal，非法字节替换为 U+FFFD)。
 *
 * 二进制文件一律按 latin1 逐字节转文本(1 字节 = 1 字符)，由调用方走 latin1
 * 字节透明通道插入(发送时逐字节还原，与 packetCharset 的二进制包模式同链)。
 * 抽成纯函数便于 node --experimental-strip-types 单测。
 */

// BOM → 编码名(无 BOM 返回 '')
export function bomCharsetOf(bytes: Uint8Array): string {
    if (bytes.length >= 3 && bytes[0] === 0xEF && bytes[1] === 0xBB && bytes[2] === 0xBF) return 'UTF-8'
    if (bytes.length >= 2 && bytes[0] === 0xFF && bytes[1] === 0xFE) return 'UTF-16LE'
    if (bytes.length >= 2 && bytes[0] === 0xFE && bytes[1] === 0xFF) return 'UTF-16BE'
    return ''
}

// chardet 的 latin1 类结果属"无信息"猜测：不采用，交给 UTF-8 兜底
export function isNoInfoCharset(cs: string): boolean {
    return !cs || /^auto$/i.test(cs) || /latin1|iso-8859-1|ascii/i.test(cs)
}

/** TextDecoder 支持的 label 归一化：'UTF-16' 这类不合法 label 映射为合法形式；不支持时返回 '' */
export function decoderLabel(charset: string): string {
    const c = (charset || '').trim()
    if (!c) return ''
    if (/^utf-?16le$/i.test(c)) return 'utf-16le'
    if (/^utf-?16be$/i.test(c)) return 'utf-16be'
    if (/^utf-?16$/i.test(c)) return 'utf-16le' // 无 BOM 方向信息时按小端兜底
    return c.toLowerCase()
}

/**
 * 按指定编码把文件字节解码为文本：
 *   BOM 优先 → UTF-8 严格校验 → 探测编码 → UTF-8 兜底。
 * @param bytes      文件原始字节
 * @param probed     主进程 DetectEncoding 的探测结果(可为空)
 * @param binary     文件已判定为二进制(此时不走文本解码分支)
 * @returns charset 实际使用的编码('' = 二进制)；text 解码后的文本(二进制按 latin1 逐字节)
 */
export function decodeFileBytes(
    bytes: Uint8Array,
    probed: string,
    binary: boolean
): { charset: string; text: string } {
    // BOM 检测提前：UTF-16 文本文件含大量 NUL 字节，会被字节启发式误判为二进制，
    // 有 BOM 时无论调用方判定为何都按 BOM 编码解码
    const bom = bomCharsetOf(bytes)
    // 二进制文件：latin1 逐字节转文本(1 字节 = 1 字符)，绝不做字符集解码
    if (binary && !bom) {
        let s = ''
        for (let i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i])
        return { charset: '', text: s }
    }
    if (bom) {
        try {
            return { charset: bom, text: new TextDecoder(decoderLabel(bom)).decode(bytes) }
        } catch { /* BOM label 异常时落入下方通用链 */ }
    }
    // UTF-8 严格校验：通过即无歧义(GBK/GB2312 字节流极少能通过 fatal UTF-8 校验)
    try {
        return { charset: 'UTF-8', text: new TextDecoder('utf-8', { fatal: true }).decode(bytes) }
    } catch { /* 非 UTF-8，按探测编码继续 */ }
    const probedLabel = decoderLabel(isNoInfoCharset(probed) ? '' : probed)
    if (probedLabel) {
        try {
            return { charset: probed.toUpperCase(), text: new TextDecoder(probedLabel, { fatal: false }).decode(bytes) }
        } catch { /* 主进程给的编码名浏览器不认识，落 UTF-8 兜底 */ }
    }
    return { charset: 'UTF-8', text: new TextDecoder('utf-8').decode(bytes) }
}

/**
 * 多段字节顺序拼接（文本包 + 二进制文件的字节级插入用：
 *   [前缀文本按包编码编码回的字节, 文件字节, 后缀文本编码回的字节] → 一段完整字节流，
 * 由调用方转 latin1 文本装载(整包切 latin1 字节透明模式，发送逐字节还原，100% 无损)。
 */
export function joinBytes(...parts: Uint8Array[]): Uint8Array {
    const total = parts.reduce((n, p) => n + p.length, 0)
    const merged = new Uint8Array(total)
    let offset = 0
    for (const p of parts) {
        merged.set(p, offset)
        offset += p.length
    }
    return merged
}

// 插入文件的字节上限：编辑器已改为视口虚拟化（2026-10-21），但插入仍要复制整段
// 字节/文本并做编码转换，超大文件会长时间占住主线程，直接拒绝并提示
export const FILE_INSERT_MAX_BYTES = 20 * 1024 * 1024
