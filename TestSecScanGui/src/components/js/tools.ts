import { eventBus }  from '@/components/js/utils/eventBus';
// 重放字段口径归一化（纯模块，便于单测）：见该文件顶部说明
import { decodeMaybeBase64Text } from '@/components/js/utils/replayPacketText';
// 引入TCP事件总线

type DecodeParams = {
    rawBytes: Uint8Array
    encoding?: string
    header?: string
}

// 打印日志 参数3 0=扫描日志 1=重要日志 2=普通扫描日志 3=详细日志
//
// ★★ 载荷字段名必须是 TipsInfo1 / TipsInfo2（2026-10-15 修复）★★
// 消费方 StatusBar.vue 的 `updateTipMsg` 处理器读的是 `data?.TipsInfo1` / `data?.TipsInfo2`
// （与 MsgTips 通道同形，见 ImageRenderPanel / MdRenderPanel 两个正确样本）。
// 本函数曾发射 `Tips1` / `Tips2` —— 字段名对不上 ⇒ `newMsg` 恒为空 ⇒ 被 `if (newMsg)` 拦掉：
// **状态栏提示条不显示、也不进「日志信息」缓冲区**，整条调用链（29 处调用点，含
// 「节点配置保存成功」等保存结果提示）全部静默丢失，用户点保存后完全不知道是否成功。
// 修复后与 MsgTips 通道对齐，两条通道的消费逻辑可共用同一套字段口径。
export function Log(Tips1: string, Tips2: string, level: number): void {
    eventBus.emit('updateTipMsg', {
        TipsInfo1: Tips1,
        TipsInfo2: Tips2,
        level
    });
}


//判断是否是json数据并进行解析
export function safeParseMessage(jsonStr: string): any | null {
    let msg;
    try {
        // 尝试解析 JSON
        msg = JSON.parse(jsonStr);
    } catch (err) {

        Log('解析失败：不是合法 JSON 数据', String(err), 1);
        return null; // 解析失败直接返回 null
    }

    // 判断是否存在 CommandA
    if (!msg || typeof msg !== "object" || !("CommandA" in msg)) {
        Log('JSON 中没有 CommandA 键', '', 1);
        return null;
    }

    // 返回解析后的对象
    return msg;
}

/**
 * base64 → UTF-8 字符串（正确处理中文等多字节字符）
 * atob() 只能处理 latin1，UTF-8 多字节字符必须用 TextDecoder
 */
export function base64ToUtf8(base64Str: string): string {
    try {
        // 1. base64 → 二进制字节数组
        const binaryStr = atob(base64Str)
        const bytes = new Uint8Array(binaryStr.length)
        for (let i = 0; i < binaryStr.length; i++) {
            bytes[i] = binaryStr.charCodeAt(i)
        }
        // 2. Uint8Array → UTF-8 字符串
        return new TextDecoder('utf-8').decode(bytes)
    } catch (e) {
        console.warn('[Replay] base64ToUtf8 失败:', e)
        return ''
    }
}

/*二进制数据转换为Base64*/
export function toBase64(binaryStr: string): string {
    const bytes = new Uint8Array([...binaryStr].map(c => c.charCodeAt(0)))
    let binary = ''
    bytes.forEach(b => binary += String.fromCharCode(b))
    return btoa(binary)
}

/**
 * 解码 HTTP 响应的 base64 数据
 * 三层判断策略，确保文本正确显示、二进制不损坏
 */
export function decodeResponseBase64(base64Str: string): string {
    if (!base64Str) return ''

    try {
        // base64 → Uint8Array（保留完整原始字节）
        const binaryStr = atob(base64Str)
        const bytes = new Uint8Array(binaryStr.length)
        for (let i = 0; i < binaryStr.length; i++) {
            bytes[i] = binaryStr.charCodeAt(i)
        }

        // 找 \r\n\r\n 分隔符位置
        const sepIdx = findDoubleCRLF(bytes)

        if (sepIdx === -1) {
            // 没有 Body，纯 Header，直接 UTF-8 解码
            return new TextDecoder('utf-8').decode(bytes)
        }

        // Header 一定是 ASCII 兼容，用 UTF-8 解码没问题
        const headerBytes = bytes.slice(0, sepIdx)
        const headerText = new TextDecoder('utf-8').decode(headerBytes)

        // Body 字节
        const bodyBytes = bytes.slice(sepIdx + 4)

        if (bodyBytes.length === 0) {
            return headerText + '\r\n\r\n'
        }

        // 从 Header 提取 Content-Type
        const contentType = extractContentType(headerText)

        // 三层判断 Body 解码方式
        const bodyText = decodeBody(bodyBytes, contentType, binaryStr.slice(sepIdx + 4))

        return headerText + '\r\n\r\n' + bodyText

    } catch (e) {
        console.warn('[Replay] 响应解码失败，兜底整体 UTF-8 解码:', e)
        try {
            const binaryStr = atob(base64Str)
            const bytes = new Uint8Array(binaryStr.length)
            for (let i = 0; i < binaryStr.length; i++) bytes[i] = binaryStr.charCodeAt(i)
            return new TextDecoder('utf-8').decode(bytes)
        } catch {
            return ''
        }
    }
}

/**
 * 三层策略决定 Body 解码方式
 * @param {Uint8Array} bodyBytes   Body 的原始字节
 * @param {string}     contentType Content-Type 原始值（含 charset 等参数）
 * @param {string}     bodyLatin1  Body 的 latin1 字符串（二进制安全备用）
 */
function decodeBody(bodyBytes: Uint8Array, contentType: string, bodyLatin1: string): string {
    const ct = (contentType || '').toLowerCase()

    // ══ 第一层：Content-Type 里明确指定了字符集 ══
    // 例：text/html; charset=utf-8
    //     application/json; charset=gbk
    const charsetMatch = ct.match(/charset\s*=\s*([^\s;]+)/)
    if (charsetMatch) {
        const charset = charsetMatch[1].replace(/['"]/g, '').trim()
        try {
            return new TextDecoder(charset).decode(bodyBytes)
        } catch (e) {
            console.warn(`[Replay] charset "${charset}" 解码失败，降级 UTF-8:`, e)
            try {
                return new TextDecoder('utf-8').decode(bodyBytes)
            } catch {
                return bodyLatin1
            }
        }
    }

    // ══ 第二层：MIME 类型判断（text/ 或已知文本 MIME）══
    // 只取 Content-Type 的主类型部分，忽略参数
    const mimeType = ct.split(';')[0].trim()
    if (isTextMime(mimeType)) {
        // 是文本类型但没写 charset → 先尝试 UTF-8，失败再 latin1
        try {
            // 用 fatal:true 检测是否为合法 UTF-8
            return new TextDecoder('utf-8', { fatal: true }).decode(bodyBytes)
        } catch {
            // 不是合法 UTF-8（如 GBK 网页没声明 charset）→ latin1 保底
            console.warn('[Replay] 文本类型但非合法 UTF-8，使用 latin1 展示')
            return bodyLatin1
        }
    }

    // ══ 第三层：没有 Content-Type 或未知类型 → 检查二进制魔数 ══
    if (hasBinaryMagicBytes(bodyBytes)) {
        // 命中二进制文件头 → 用 latin1 保留字节（Hex 视图查看）
        return bodyLatin1
    }

    // 所有判断都没命中 → 最后尝试 UTF-8 解码
    // 用 fatal:false 宽松模式，无法解析的字节替换为 U+FFFD
    try {
        return new TextDecoder('utf-8', { fatal: false }).decode(bodyBytes)
    } catch {
        return bodyLatin1
    }
}

/**
 * 判断 MIME 类型是否为文本类型
 * 不用白名单，改用规则判断
 */
function isTextMime(mimeType: string): boolean {
    if (!mimeType) return false
    // text/ 开头的全部是文本
    if (mimeType.startsWith('text/')) return true
    // application/ 里的常见文本格式
    const textApplicationTypes = [
        'application/json',
        'application/xml',
        'application/xhtml+xml',
        'application/javascript',
        'application/ecmascript',
        'application/x-javascript',
        'application/x-www-form-urlencoded',
        'application/graphql',
        'application/ld+json',
        'application/manifest+json',
        'application/rss+xml',
        'application/atom+xml',
        'application/soap+xml',
        'application/x-yaml',
        'application/yaml',
    ]
    if (textApplicationTypes.includes(mimeType)) return true
    // +xml / +json 结尾的也是文本
    if (mimeType.endsWith('+xml') || mimeType.endsWith('+json')) return true
    return false
}

/**
 * 检查二进制文件魔数（Magic Bytes）
 * 命中则说明是二进制文件，不应该 UTF-8 解码
 */
function hasBinaryMagicBytes(bytes: Uint8Array): boolean {
    if (!bytes || bytes.length < 4) return false

    const b = bytes

    // ── 图片 ──
    // JPEG: FF D8 FF
    if (b[0] === 0xFF && b[1] === 0xD8 && b[2] === 0xFF) return true
    // PNG:  89 50 4E 47
    if (b[0] === 0x89 && b[1] === 0x50 && b[2] === 0x4E && b[3] === 0x47) return true
    // GIF:  47 49 46 38 (GIF8)
    if (b[0] === 0x47 && b[1] === 0x49 && b[2] === 0x46 && b[3] === 0x38) return true
    // BMP:  42 4D
    if (b[0] === 0x42 && b[1] === 0x4D) return true
    // WebP: 52 49 46 46 (RIFF)
    if (b[0] === 0x52 && b[1] === 0x49 && b[2] === 0x46 && b[3] === 0x46) return true
    // TIFF: 49 49 2A 00 或 4D 4D 00 2A
    if (
        (b[0] === 0x49 && b[1] === 0x49 && b[2] === 0x2A && b[3] === 0x00) ||
        (b[0] === 0x4D && b[1] === 0x4D && b[2] === 0x00 && b[3] === 0x2A)
    ) return true

    // ── 压缩 ──
    // gzip: 1F 8B
    if (b[0] === 0x1F && b[1] === 0x8B) return true
    // ZIP:  50 4B 03 04
    if (b[0] === 0x50 && b[1] === 0x4B && b[2] === 0x03 && b[3] === 0x04) return true
    // zlib: 78 9C / 78 01 / 78 DA / 78 5E
    if (b[0] === 0x78 && (b[1] === 0x9C || b[1] === 0x01 || b[1] === 0xDA || b[1] === 0x5E)) return true
    // RAR:  52 61 72 21
    if (b[0] === 0x52 && b[1] === 0x61 && b[2] === 0x72 && b[3] === 0x21) return true
    // 7z:   37 7A BC AF
    if (b[0] === 0x37 && b[1] === 0x7A && b[2] === 0xBC && b[3] === 0xAF) return true
    // Brotli（无统一魔数，跳过）

    // ── 音视频 ──
    // MP4/MOV: 00 00 00 xx 66 74 79 70
    if (
        bytes.length >= 8 &&
        b[4] === 0x66 &&
        b[5] === 0x74 &&
        b[6] === 0x79 &&
        b[7] === 0x70
    ) return true

    // MP3:  FF FB / FF F3 / FF F2 / ID3
    if (
        (b[0] === 0xFF && (b[1] === 0xFB || b[1] === 0xF3 || b[1] === 0xF2)) ||
        (b[0] === 0x49 && b[1] === 0x44 && b[2] === 0x33)
    ) return true

    // ── 文档 ──
    // PDF:  25 50 44 46 (%PDF)
    if (b[0] === 0x25 && b[1] === 0x50 && b[2] === 0x44 && b[3] === 0x46) return true

    // DOC/XLS/PPT (OLE2): D0 CF 11 E0
    if (b[0] === 0xD0 && b[1] === 0xCF && b[2] === 0x11 && b[3] === 0xE0) return true

    // ── 可执行文件 ──
    // ELF:  7F 45 4C 46
    if (b[0] === 0x7F && b[1] === 0x45 && b[2] === 0x4C && b[3] === 0x46) return true
    // PE:   4D 5A
    if (b[0] === 0x4D && b[1] === 0x5A) return true

    // ── 字体 ──
    // TTF
    if (b[0] === 0x00 && b[1] === 0x01 && b[2] === 0x00 && b[3] === 0x00) return true
    // WOFF
    if (b[0] === 0x77 && b[1] === 0x4F && b[2] === 0x46 && b[3] === 0x46) return true
    // WOFF2
    if (b[0] === 0x77 && b[1] === 0x4F && b[2] === 0x46 && b[3] === 0x32) return true

    return false
}

/** 在字节数组中找 \r\n\r\n 的位置 */
function findDoubleCRLF(bytes: Uint8Array): number {
    for (let i = 0; i < bytes.length - 3; i++) {
        if (
            bytes[i] === 0x0D && bytes[i + 1] === 0x0A &&
            bytes[i + 2] === 0x0D && bytes[i + 3] === 0x0A
        ) {
            return i
        }
    }
    return -1
}

/** 从 Header 文本中提取 Content-Type 完整值 */
function extractContentType(headerText: string): string {
    const match = headerText.match(/^content-type:\s*([^\r\n]+)/im)
    return match ? match[1].trim() : ''
}

/*请求包处理*/

/**
 * 把 CodeMirror 的字符索引（charIndex）转换为 rawBytes 的字节偏移
 */
export function charIndexToByteOffset(rawBytes: Uint8Array, charIndex: number): number {
    const text = new TextDecoder('utf-8', { fatal: false }).decode(rawBytes)

    let byteOffset = 0
    for (let i = 0; i < charIndex && i < text.length; i++) {
        const codePoint = text.codePointAt(i)
        if (codePoint === undefined) break

        if (codePoint <= 0x7F) {
            byteOffset += 1
        } else if (codePoint <= 0x7FF) {
            byteOffset += 2
        } else if (codePoint <= 0xFFFF) {
            byteOffset += 3
        } else {
            byteOffset += 4
            i++
        }
    }
    return byteOffset
}

/**
 * 将 HttpCapturedFlow 构造为完整原始 HTTP 请求包
 */
export function buildRawHttpRequest(flow: any): Uint8Array {
    if (!flow) return new Uint8Array()

    const encoder = new TextEncoder()

    const method = flow.Method || 'GET'
    const url = flow.URL || '/'
    const proto = flow.Proto || 'HTTP/1.1'

    let requestLine = `${method} ${url} ${proto}\r\n`

    // 该字段可能是 base64（控制器流量行）也可能是纯文本（审计/AI 面板），先统一还原（见上）
    let headers = decodeMaybeBase64Text(flow.RequestHeadersRaw || '')
    headers = headers.replace(/\r?\n/g, '\r\n')
    headers = headers.replace(/(\r\n)+$/, '\r\n')

    if (!/^\s*Host:/im.test(headers)) {
        let host = ''
        try {
            const u = new URL(flow.Domain)
            host = u.host
        } catch {
            host = flow.Domain || ''
        }
        headers = `Host: ${host}\r\n` + headers
    }

    let bodyBytes = new Uint8Array()

    if (flow.RequestBody) {
        try {
            const binary = atob(flow.RequestBody)
            bodyBytes = new Uint8Array(binary.length)
            for (let i = 0; i < binary.length; i++) {
                bodyBytes[i] = binary.charCodeAt(i)
            }
        } catch (e) {
            console.warn('base64 decode failed', e)
        }
    }

    if (/Content-Length:/i.test(headers)) {
        headers = headers.replace(
            /Content-Length:\s*\d+/i,
            `Content-Length: ${bodyBytes.length}`
        )
    } else if (bodyBytes.length > 0) {
        headers += `Content-Length: ${bodyBytes.length}\r\n`
    }

    const headBytes = encoder.encode(requestLine + headers + '\r\n')

    const result = new Uint8Array(headBytes.length + bodyBytes.length)
    result.set(headBytes, 0)
    result.set(bodyBytes, headBytes.length)

    return result
}

/**
 * Uint8Array → base64
 */
export function uint8ArrayToBase64(bytes: Uint8Array | string): string {
    let binary = ''

    if (typeof bytes === 'string') {
        bytes = new TextEncoder().encode(bytes)
    }

    const chunkSize = 8192
    for (let i = 0; i < bytes.length; i += chunkSize) {
        const chunk = (bytes as Uint8Array).subarray(i, i + chunkSize)
        binary += String.fromCharCode.apply(null, Array.from(chunk))
    }

    return btoa(binary)
}

/**
 * byteOffset → charIndex
 */
export function byteOffsetToCharIndex(rawBytes: Uint8Array, byteOffset: number): number {
    const sliced = rawBytes.slice(0, byteOffset)
    const text = new TextDecoder('utf-8', { fatal: false }).decode(sliced)
    return text.length
}

/**
 * 解析多行请求头文本为 KV 数组
 * 支持格式：Key: Value（每行一条）
 */
export function parseBulkHeaders(text: string): Array<{ key: string; value: string; enabled: boolean }> {
    const result: Array<{ key: string; value: string; enabled: boolean }> = []

    for (const line of (text || '').split('\n')) {
        const idx = line.indexOf(':')
        if (idx > 0) {
            const key = line.slice(0, idx).trim()
            const value = line.slice(idx + 1).trim()
            if (key) result.push({ key, value, enabled: true })
        }
    }
    return result
}

/**
 * 参数1 传入要转换的编码数据,自动将GB2312等转换为UTF8编码
 * 参数2 当前编码 如GB2312
 * 参数3 多行文本协议头
 * 返回 最终返回编码为UTF8编码
 */
export async function AutoToDecode({
                                       rawBytes,
                                       encoding = 'UTF-8',
                                       header = ''
                                   }: DecodeParams): Promise<string> {
    const bodyTextObj = await window.api?.decode(rawBytes, encoding, header)

    if (bodyTextObj.type === "bytes") {
        return new TextDecoder('utf-8').decode(bodyTextObj.data)
    }

    return bodyTextObj.data
}

/*export async function AutoToDecode(
    rawBytes: Uint8Array,
    encoding: string,
    header: string
): Promise<string> {
    const bodyTextObj = await window.api?.decode(rawBytes, encoding, header)

    if (bodyTextObj.type === "bytes") {
        return new TextDecoder('utf-8').decode(bodyTextObj.data)
    }

    return bodyTextObj.data
}*/

/** 提交编码反转（异步），将UTF8编码反转为GB2312等编码 */
export async function AutoToEncode(
    input: string,
    encoding: string,
    header: string
): Promise<Uint8Array> {
    const bodyTextObj = await window.api?.encode(input, encoding, header)

    if (bodyTextObj.type === "text") {
        return new Uint8Array(bodyTextObj.data)
    }

    return bodyTextObj.data
}

/** 编码识别函数 */
export async function DetectEncoding(
    header: string,
    rawBytes: Uint8Array
): Promise<string> {
    return await window.api?.DetectEncoding(header, rawBytes)
}

/** 获取编码类型 */
export async function getEncodingType(
    excludes: string[]
): Promise<any> {
    return await window.api?.getEncodingType(excludes)
}

/*格式化Url地址*/
export function buildFullURL(r: any): string {
    try {
        if (r.URL && /^https?:\/\//i.test(r.URL)) {
            return r.URL
        }

        const base = buildBaseURL(r)
        if (!base) return ''

        const u = new URL(base)

        if (r.URL) {
            u.pathname = r.URL.startsWith('/') ? r.URL : '/' + r.URL
        } else {
            u.pathname = '/'
        }

        return u.toString()
    } catch {
        return ''
    }
}

export function buildBaseURL(r: any): string {
    try {
        if (/^https?:\/\//i.test(r.Domain)) {
            const u = new URL(r.Domain)
            u.protocol = r.TLS === 'true' ? 'https' : 'http'
            return `${u.protocol}//${u.host}`
        }

        const scheme = r.TLS === 'true' ? 'https' : 'http'
        const u = new URL(`${scheme}://${r.Domain}`)
        return `${u.protocol}//${u.host}`
    } catch {
        return ''
    }
}

export async function base64ToDisplay(
    b64: string,
    PageEncoding: string,
    headerTextStr: string
): Promise<string> {
    if (!b64) return ''

    let bytes: Uint8Array

    try {
        const binary = atob(b64)
        bytes = new Uint8Array(binary.length)
        for (let i = 0; i < binary.length; i++) {
            bytes[i] = binary.charCodeAt(i)
        }
    } catch {
        return b64
    }

    let separatorIdx = -1
    let separatorLen = 4

    for (let i = 0; i < bytes.length - 3; i++) {
        if (
            bytes[i] === 0x0d && bytes[i + 1] === 0x0a &&
            bytes[i + 2] === 0x0d && bytes[i + 3] === 0x0a
        ) {
            separatorIdx = i
            separatorLen = 4
            break
        }
    }

    if (separatorIdx === -1) {
        for (let i = 0; i < bytes.length - 1; i++) {
            if (bytes[i] === 0x0a && bytes[i + 1] === 0x0a) {
                separatorIdx = i
                separatorLen = 2
                break
            }
        }
    }

    const headerBytes = bytes.slice(0, separatorIdx)
    const headerText = new TextDecoder('latin1').decode(headerBytes)
    const separator = separatorLen === 4 ? '\r\n\r\n' : '\n\n'

    const bodyBytes = bytes.slice(separatorIdx + separatorLen)

    if (separatorIdx === -1) {
        return await AutoToDecode({
            rawBytes: bodyBytes,
            encoding: PageEncoding,
            header: headerTextStr
        })
    }



    if (bodyBytes.length === 0) {
        return headerText + separator
    }

    const bodyText = await AutoToDecode({
        rawBytes: bodyBytes,
        encoding: PageEncoding,
        header: headerTextStr
    })
    const cleanBody = bodyText.replace(/\uFFFD/g, '.')

    return headerText + separator + cleanBody
}

// string → Uint8Array（HTTP头用）
export function strToUint8(str: string): Uint8Array {
    return new TextEncoder().encode(str)
}

// 拼接 Uint8Array（关键函数）
export function concatBytes(...arrays: Uint8Array[]): Uint8Array {
    const totalLen = arrays.reduce((sum, arr) => sum + arr.length, 0)
    const result = new Uint8Array(totalLen)

    let offset = 0
    for (const arr of arrays) {
        result.set(arr, offset)
        offset += arr.length
    }

    return result
}

// 从 byte 解析状态行（只取第一行）
export function parseStatusFromBytes(bytes: Uint8Array): string {
    const text = new TextDecoder().decode(bytes.slice(0, 100))
    const line = text.split('\r\n')[0]
    return line || ''
}

/**
 * base64 编码的原始 HTTP 报文 → 编辑器可读字符串
 */
export async function b64ToEditorText(
    b64: string,
    PageEncoding: string
): Promise<string> {
    if (!b64) return ''

    let bytes: Uint8Array

    try {
        const binary = atob(b64)
        bytes = new Uint8Array(binary.length)
        for (let i = 0; i < binary.length; i++) {
            bytes[i] = binary.charCodeAt(i)
        }
    } catch {
        return b64
    }

    let sepIdx = -1
    let sepLen = 4

    for (let i = 0; i < bytes.length - 3; i++) {
        if (
            bytes[i] === 0x0d && bytes[i + 1] === 0x0a &&
            bytes[i + 2] === 0x0d && bytes[i + 3] === 0x0a
        ) {
            sepIdx = i
            sepLen = 4
            break
        }
    }

    if (sepIdx === -1) {
        for (let i = 0; i < bytes.length - 1; i++) {
            if (bytes[i] === 0x0a && bytes[i + 1] === 0x0a) {
                sepIdx = i
                sepLen = 2
                break
            }
        }
    }

    if (sepIdx === -1) {
        return await AutoToDecode({
            rawBytes: bytes,
            encoding: PageEncoding,
            header: ''
        })
    }

    const headerBytes = bytes.slice(0, sepIdx)
    const headerText = new TextDecoder('latin1').decode(headerBytes)
    const separator = sepLen === 4 ? '\r\n\r\n' : '\n\n'

    const bodyBytes = bytes.slice(sepIdx + sepLen)

    if (bodyBytes.length === 0) return headerText + separator

    const bodyText = await AutoToDecode({
        rawBytes: bodyBytes,
        encoding: PageEncoding,
        header: headerText
    })
    const cleanBody = bodyText.replace(/\uFFFD/g, '.')

    return headerText + separator + cleanBody
}

/* =========================
   window.api 类型兜底声明（不改逻辑）
   ========================= */

/*
declare global {
    interface Window {
        api?: {
            decode: (rawBytes: Uint8Array, encoding: string, header: string) => any
            encode: (input: string, encoding: string, header: string) => any
            DetectEncoding: (header: string, rawBytes: Uint8Array) => Promise<string>
            getEncodingType: (excludes: string) => Promise<any>
        }
    }
}*/
