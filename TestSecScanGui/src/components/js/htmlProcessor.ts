// 文件名:htmlProcessor.ts
// 2026-12-06：图片分支（buildImageRenderHtml）用到两个零依赖工具 —— base64 判定的唯一口径、.ts 取文案入口。
// 本文件会被单测直接 import、也会被打进报文编解码 Worker，所以**只允许零依赖模块**
// （别引入 packetCharset：它带主进程 IPC，Worker 与单测都加载不了）。
import { isBase64Text } from './utils/base64Text.ts'
import { tt } from './utils/i18nText.ts'
// HTML XSS 转义（基础安全处理）
// ==============================
// 用于防止 HTML 被直接执行（比如 <script> 注入）
export function escapeHtml(str: string): string {
    if (!str) return ''
    return str
        .replace(/&/g, '&amp;')   // 转义 &
        .replace(/</g, '&lt;')    // 转义 <
        .replace(/>/g, '&gt;')    // 转义 >
        .replace(/"/g, '&quot;')  // 转义 "
        .replace(/'/g, '&#39;')   // 转义 '
}

// JSON 体美化 + HTML 转义（2026-11-08 抽出，buildRenderHtmlFromText 与 body-only 早退共用）。
// 必须先转义再进 <pre>：JSON.stringify 不转义 < / >，值里的 <script>、<!-- 会被 iframe
// 按 HTML 解析吞掉整段内容（渲染空白的主因之一）。
export function formatJsonBody(body: string): string {
    let pretty = body
    try {
        pretty = JSON.stringify(JSON.parse(body), null, 2)
    } catch {
        // 解析失败（截断/空体/非标准 JSON）：按原文转义展示，绝不静默置空
    }
    return `<pre>${escapeHtml(pretty)}</pre>`
}


// ======================================================
// 图片正文渲染（2026-12-06）
// ======================================================
// 用户报障：「新建Web任务 > 扫描URL」的响应是图片（Content-Type: image/png）时点「渲染」，
// iframe 里显示的却是一串 base64。排查全 GUI 六个「渲染」入口（扫描URL / 拦截数据包 / 数据包重放 /
// 漏洞详情 / POC 测试验证 / 爆破报文查看器），对图片各写各的：
//   · 扫描URL：渲染分支被「只在普通视图解码」的门控跳过了解码，base64 原文直接当了报文；
//   · 拦截 / 爆破：没有图片分支，二进制体被当纯文本塞进 pre 显示乱码；
//   · 重放：图片字节取自「已解码文本」，而显式编码 / 域名编码表会让二进制判定失效，
//     图片被按 UTF-8 解码成替换符后再拼回 base64 ⇒ 破图；
//   · 漏洞详情 / POC 测试：只认行字段或按 latin1 还原，文本口径一变就错。
// 这里收口成一份实现（buildImageRenderHtml），原则只有一条 ——
// **图片字节只认「能无损还原成原始字节」的来源**，按顺序：
//   ① 调用方给的正文 base64（从原始报文字节里切出来的，最权威）；
//   ② 已解码文本按其字节口径还原（见 bodyBytesOfRenderText）；
//   ③ 都拿不到就给明确提示，绝不把 base64 / 乱码当页面内容显示。

/** 已解码报文文本的字节口径（决定怎么从文本还原出原始字节） */
export type RenderTextEncoding = 'latin1' | 'utf8'

/** 图片渲染页的补充入参（全部可选；老调用方不传也成立） */
export interface RenderImageOptions {
    /**
     * 正文 base64 的权威来源（调用方按需求值；返回空 = 没有）。优先于「从文本还原字节」：
     * 文本可能已被按字符集解码（显式编码 / 域名编码表会让二进制判定失效）或被规范化过，
     * 不再 1 字符 = 1 字节；能从原始报文字节里切出正文就别从文本猜。
     */
    bodyBase64?: () => string | null | undefined
    /** 已解码文本的字节口径（见 bodyBytesOfRenderText），默认 latin1 */
    textEncoding?: RenderTextEncoding
    /**
     * 图片字节无法还原时 iframe 里显示的提示。语言文案由调用方传入（与 emptyBodyHint 同一范式）：
     * 本文件也会跑在报文编解码 Worker 里，那边没有注入翻译器；不传则用 tt 取 common.renderImageLossy。
     */
    lossyHint?: string
}

/** Content-Type 是否图片：是则返回小写主类型（已剥 `; charset=...` 等参数），否则空串 */
export function imageMimeTypeOf(contentType: string): string {
    const main = String(contentType || '').split(';')[0].trim().toLowerCase()
    return main.startsWith('image/') ? main : ''
}

/**
 * 把「已解码报文文本」的正文还原成原始字节；无法无损还原返回 null。
 *   latin1：GUI 侧由原始字节解出的二进制包（1 字符 = 1 字节）。出现 > 0xFF 的字符，说明文本已被
 *           按字符集解码过（U+FFFD / 多字节字符），字节不可还原。
 *   utf8：  节点侧 Go string 经 JSON 回传的文本 —— 非法 UTF-8 字节在序列化时被替换成 U+FFFD。
 *           出现 U+FFFD 即字节在传输层已失真；否则按 UTF-8 重新编码就是原始字节。
 */
export function bodyBytesOfRenderText(body: string, encoding: RenderTextEncoding): Uint8Array | null {
    if (encoding === 'utf8') {
        if (body.includes('\uFFFD')) return null
        // 孤立代理项（不成对的 UTF-16 代理）会被 TextEncoder 静默编成替换符 → 同样视为失真
        for (let i = 0; i < body.length; i++) {
            const c = body.charCodeAt(i)
            if (c >= 0xD800 && c <= 0xDBFF) {
                const next = body.charCodeAt(i + 1)
                if (next >= 0xDC00 && next <= 0xDFFF) { i++; continue }
                return null
            }
            if (c >= 0xDC00 && c <= 0xDFFF) return null
        }
        return new TextEncoder().encode(body)
    }
    const out = new Uint8Array(body.length)
    for (let i = 0; i < body.length; i++) {
        const c = body.charCodeAt(i)
        if (c > 0xFF) return null
        out[i] = c
    }
    return out
}

/** 报文里正文起点的下标：首个「空行」之后；没有空行返回 -1。逐行判定，CRLF / LF / 混排都认 */
function bodyOffsetOf(length: number, byteAt: (i: number) => number): number {
    let lineStart = 0
    for (let i = 0; i < length; i++) {
        if (byteAt(i) !== 10) continue                 // 只在行尾（LF）处判定
        let lineEnd = i
        if (lineEnd > lineStart && byteAt(lineEnd - 1) === 13) lineEnd--   // 去掉行尾 CR
        if (lineEnd === lineStart) return i + 1        // 空行：正文从换行之后开始
        lineStart = i + 1
    }
    return -1
}

/** 原始报文字节里正文段的起始下标（首个空行之后）；没有空行返回 -1 */
export function bodyOffsetOfBytes(bytes: Uint8Array): number {
    return bodyOffsetOf(bytes.length, (i) => bytes[i])
}

/**
 * 报文文本里正文之前的全部内容：状态行 / 请求行 + 协议头 + 首个空行的换行（到该空行的行尾为止）。
 * 约定 `text.slice(返回值.length)` 就是正文（与 bodyOffsetOfBytes 的字节下标同口径，调用方据此切正文）。
 * 没有空行返回空串（整段都是正文）。
 */
export function packetHeaderText(text: string): string {
    const s = String(text || '')
    const off = bodyOffsetOf(s.length, (i) => s.charCodeAt(i))
    return off < 0 ? '' : s.slice(0, off)
}

/** 字节 → base64。8KB 分块：btoa(String.fromCharCode(...bytes)) 对大图会栈溢出（展开参数有上限） */
export function bytesToBase64Chunked(bytes: Uint8Array): string {
    const CHUNK = 8192
    let binary = ''
    for (let i = 0; i < bytes.length; i += CHUNK) {
        binary += String.fromCharCode.apply(null, bytes.subarray(i, Math.min(i + CHUNK, bytes.length)) as unknown as number[])
    }
    return btoa(binary)
}

/** 调用方给的正文 base64 是否可用（非 base64 / 空串一律不用，退回从文本还原）；顺带去掉换行包装 */
function asDataUriBase64(raw: unknown): string {
    if (typeof raw !== 'string' || !raw || !isBase64Text(raw)) return ''
    return /[\r\n]/.test(raw) ? raw.replace(/[\r\n]/g, '') : raw
}

/** iframe 内的提示页（暗底红字，与其它渲染分支的暗色页一致） */
function renderHintPage(text: string): string {
    return `<!DOCTYPE html><html><head><meta charset="utf-8"></head><body style="margin:0;padding:12px 14px;font-family:'JetBrains Mono','Consolas',monospace;font-size:12.5px;line-height:1.6;color:#f87171;background:#1e1e1e;white-space:pre-wrap;word-break:break-all;">${escapeHtml(text || '')}</body></html>`
}

/**
 * 图片正文 → 可渲染的图片页（img 的 data URI，暗底居中、等比缩放）。
 * 各「渲染」入口的 image/* 分支统一走这里；字节来源与失真判定见本节开头的说明。
 *
 * @param contentType 响应头里的 Content-Type 原值（可带 `; charset=...` 等参数）
 * @param body        已解码报文文本的正文段（二进制包 = 字节透明文本）
 * @param opts        正文 base64 的权威来源 / 文本字节口径 / 提示文案（见 RenderImageOptions）
 */
export function buildImageRenderHtml(contentType: string, body: string, opts: RenderImageOptions = {}): string {
    const mime = imageMimeTypeOf(contentType) || 'application/octet-stream'
    let bodyBase64 = ''
    try {
        bodyBase64 = asDataUriBase64(opts.bodyBase64?.())
    } catch (e) {
        console.warn('[渲染] 取图片正文字节失败，退回从已解码文本还原', e)
    }
    let notImageBytes = false
    if (!bodyBase64) {
        const trimmed = body.trim()
        const bytes = trimmed ? bodyBytesOfRenderText(body, opts.textEncoding || 'latin1') : null
        if (bytes && bytes.length > 0) {
            // 正文本身是一段 base64 文本：不是图片字节（调用方没把报文解码，或服务端返回的就是 base64 文本）。
            // 任何真实图片格式的字节都不可能只含 base64 字母表里的字符；按这段文本拼 <img> 只会得到一张破图，
            // 所以不出图、走下面的提示。权威来源（bodyBase64）给的字节不受这条影响。
            if (isBase64Text(trimmed)) notImageBytes = true
            else bodyBase64 = bytesToBase64Chunked(bytes)
        }
    }
    if (bodyBase64) {
        return `<html><head><meta charset="utf-8"></head><body style="margin:0;background:#1e1e1e;display:flex;align-items:center;justify-content:center;min-height:100vh;"><img src="data:${mime};base64,${bodyBase64}" style="max-width:100%;max-height:100vh;object-fit:contain;" /></body></html>`
    }
    // 字节拿不到：响应体为空 vs 有内容但已失真 / 不是图片字节，给出对应提示
    // （绝不把 base64 / 乱码当页面内容显示，也不拼破图）
    return renderHintPage(body.trim() ? (opts.lossyHint || tt('common.renderImageLossy')) : tt('common.renderImageEmpty'))
}

// ======================================================
// 核心：HTTP 报文文本 → 可渲染 HTML
// ======================================================
// rawText     : **已解码**的完整报文文本（header + body）。★ 入参口径是文本不是 base64：
//               调用方必须先走共享编码链（`decodePacketToText` / `decodePacketTextSync`，
//               utils/packetCharset.ts）把字节按正确字符集解成文本再传进来。
//               2026-10-16 之前这里收的是 base64 并在内部 `atob` —— 字节被逐字节摊成
//               latin1 字符，UTF-8/GBK 站点的渲染页整页乱码（用户报障）。
// source      : 0=请求 1=响应（图片分支据此取 RequestBody/ResponseBody 的 base64）
// currentRow  : 当前选中数据行（用于 URL / headers / body）
export function buildRenderHtmlFromText(rawText: string, source: any, currentRow: any, opts?: RenderImageOptions): string {

    if (!rawText) return ''
    const text: string = rawText

    // ==============================
    //  拆分 Header / Body
    // ==============================
    // HTTP 协议中 header 和 body 用空行分隔
    const sep = text.includes('\r\n\r\n') ? '\r\n\r\n' : '\n\n'
    const idx = text.indexOf(sep)

    // 无头（body-only）报文：疑似 JSON（{ / [ 开头）按 JSON 格式化转义展示；
    // 否则维持原文直出（HTML 片段仍按 HTML 渲染）。2026-11-08：
    // 旧实现一律原文直出，JSON 里的 <script>/<!-- 在 iframe 里把内容"吃掉"成空白。
    if (idx === -1) {
        const t = text.trim()
        if (t.startsWith('{') || t.startsWith('[')) return formatJsonBody(text)
        return text
    }

    const headers = text.substring(0, idx)
    let body = text.substring(idx + sep.length)

    // ==============================
    // 提取 Content-Type
    // ==============================
    // 2026-12-06：改用行首锚定的 getHeaderValue（与 buildReplayRenderHtml 同一口径）。旧正则
    // /Content-Type:\s*([^\r\n]+)/i 没有锚定行首：排在真正的 Content-Type 前面、名字或值里带「Content-Type:」
    // 的头（如 `X-Content-Type: …`、`Set-Cookie: …=Content-Type:%20text/html`）会被当成 Content-Type，
    // 图片响应于是落进纯文本分支显示乱码。
    const contentType = getHeaderValue(headers, 'Content-Type').toLowerCase()


    // ======================================================
    // 🟡 ① 图片类型处理（image/*）
    // ======================================================
    if (imageMimeTypeOf(contentType)) {
        // 2026-12-06：收口到 buildImageRenderHtml。正文 base64 的取用顺序：调用方传入的权威来源
        // （opts.bodyBase64，从当前显示的报文字节里切）→ 行上的 RequestBody/ResponseBody（Go []byte
        // 经 JSON 序列化即正文 base64）→ 从已解码文本还原字节。旧实现只认行字段：行上没有就显示
        // 「无图片数据」，字段不是 base64 就拼出破图，提示文案还硬编码了中文。
        const rowBodyBase64 = source === 1 ? currentRow?.value?.ResponseBody : currentRow?.value?.RequestBody
        return buildImageRenderHtml(contentType, body, {
            bodyBase64: opts?.bodyBase64 ?? (() => rowBodyBase64),
            textEncoding: opts?.textEncoding,
            lossyHint: opts?.lossyHint,
        })
    }


    // ======================================================
    // 🟢 ② HTML 渲染（核心逻辑）
    // ======================================================
    if (contentType.includes('text/html')) {

        // 当前请求 URL
        const baseUrl = currentRow.value?.URL || ''

        // 拼接完整资源地址（用于修复相对路径）
        const urlAdd = joinUrl(
            currentRow.value?.Domain,
            baseUrl,
            currentRow.value?.RequestHeadersRaw
        )

        // 注入 CSP（允许 inline script，否则 iframe 会被拦）
        /*     const csp = `<meta http-equiv="Content-Security-Policy" content="script-src 'unsafe-inline' 'unsafe-eval' * data: blob:;">`

             // 插入 CSP + base 标签（用于相对路径解析）
             if (body.includes('<head>')) {
                 body = body.replace('<head>', `<head>${csp}<base href="${baseUrl}">`)
             } else {
                 body = `${csp}<base href="${baseUrl}">` + body
             }*/

        // 移除原页面 CSP（避免冲突）
        body = removeCSP(body)

        // 修复资源路径（css/js/img）
        body = fixResourceUrl(body, urlAdd)

        return body
    }


    // ======================================================
    // 🔵 ③ JSON 格式化展示
    // ======================================================
    // 2026-11-08：JSON.stringify 不转义 < / >，响应值里的 <script>/<!-- 会被 iframe
    // 按 HTML 解析"吃掉"整段内容（安全测试的 JSON 响应 payload 密集，表现为大片空白）。
    // 统一走 formatJsonBody：美化 + HTML 转义后再进 <pre>（对齐 buildReplayRenderHtml 的口径）。
    if (contentType.includes('application/json')) {
        return formatJsonBody(body)
    }


    // ======================================================
    // ⚪ ④ 默认纯文本
    // ======================================================
    return `<pre>${escapeHtml(body)}</pre>`
}


// ======================================================
// 🚫 移除/替换 CSP（避免页面阻止脚本执行）
// ======================================================
function removeCSP(html: string): string {

    // 删除原有 CSP meta
    let htmlData = html
        .replace(/<meta[^>]+Content-Security-Policy[^>]*>/gi, '')

    // 注入宽松 CSP（调试/渲染用）
    const csp = `
<meta http-equiv="Content-Security-Policy"
content="
default-src * 'self' 'unsafe-inline' 'unsafe-eval' data: blob:;
script-src * 'self' 'unsafe-inline' 'unsafe-eval';
style-src * 'self' 'unsafe-inline';
img-src * data: blob: *;
">
`

    // 插入到 head
    return htmlData.includes('<head>')
        ? htmlData.replace('<head>', `<head>${csp}`)
        : csp + htmlData
}


// ======================================================
// 🔧 资源重写（src/href + css url）
// ======================================================
function rewriteAllResources(html: string, baseUrl: string): string {
    if (!html) return html

    try {
        const urlObj = new URL(baseUrl)
        const origin = urlObj.origin
        const basePath = baseUrl.substring(0, baseUrl.lastIndexOf('/') + 1)

        // ------------------------------
        // 处理 src / href
        // ------------------------------
        html = html.replace(/(src|href)\s*=\s*(['"])(.*?)\2/gi,
            (m, attr, quote, url) => {

                // 已经是绝对路径直接跳过
                if (/^(https?|data|blob|javascript:)/i.test(url)) return m

                let abs = ''

                if (url.startsWith('//')) {
                    abs = urlObj.protocol + url
                } else if (url.startsWith('/')) {
                    abs = origin + url
                } else {
                    abs = new URL(url, basePath).href
                }

                return `${attr}=${quote}${abs}${quote}`
            }
        )

        // ------------------------------
        // 处理 CSS url(...)
        // ------------------------------
        html = html.replace(/url\((['"]?)(.*?)\1\)/gi, (m, q, url) => {

            if (/^(https?|data:|blob:)/i.test(url)) return m

            let abs = ''

            if (url.startsWith('/')) {
                abs = origin + url
            } else {
                abs = new URL(url, basePath).href
            }

            return `url("${abs}")`
        })

        return html
    } catch (e) {
        return html
    }
}


// ======================================================
//  header 解析（HTTP raw -> object）
// ======================================================
function parseHeaders(headerText: string): Record<string, string> {
    if (!headerText) return {}

    const headers: any = {}

    headerText.split(/\r?\n/).forEach(line => {
        const idx = line.indexOf(':')
        if (idx === -1) return

        const key = line.slice(0, idx).trim().toLowerCase()
        const value = line.slice(idx + 1).trim()

        headers[key] = value
    })

    return headers
}


// ======================================================
//  URL 拼接（核心：兼容各种异常 URL）
// ======================================================
export function joinUrl(baseUrl: string, path: string, rawHeaders: any = ''): string {

    if (!path) return ''

    path = path.trim()

    //  解析 headers
    const headers = typeof rawHeaders === 'string'
        ? parseHeaders(rawHeaders)
        : rawHeaders || {}

    //  如果 path 已经是完整 URL
    if (/^https?:\/\//i.test(path)) {
        return path
    }

    //  处理协议相对路径 //xxx
    if (/^\/\//.test(path)) {
        return 'https:' + path
    }

    //  推断协议
    let protocol = 'https:'

    if (baseUrl) {
        const match = baseUrl.match(/^https?:\/\//i)
        if (match) {
            protocol = match[0].replace(/\/+$/, '')  // 关键：变成 https:
        } else {
            const hdrProto =
                headers['x-forwarded-proto'] ||
                headers['proto'] ||
                headers['scheme']

            if (hdrProto) {
                protocol = hdrProto.endsWith(':')
                    ? hdrProto
                    : hdrProto + ':'
            }
        }
    }

    // 构造 base（必须是合法 URL）
    let base: URL

    try {
        base = new URL(
            /^https?:\/\//i.test(baseUrl)
                ? baseUrl
                : protocol + '//' + baseUrl
        )
    } catch (e) {
        // fallback（极端情况）
        return protocol + '//' + baseUrl + '/' + path.replace(/^\/+/, '')
    }

    //  核心：交给浏览器拼接
    const finalUrl = new URL(path, base).href

    return finalUrl
}

// ======================================================
// 修复资源路径（HTML 相对路径 -> 绝对路径）
// ======================================================
function fixResourceUrl(html: string, currentUrl: string): string {
    if (!html || !currentUrl) return html;

    try {
        const urlObj = new URL(currentUrl)
        const origin = urlObj.origin
        const basePath = currentUrl.substring(0, currentUrl.lastIndexOf('/') + 1)

        return html.replace(/(src|href)\s*=\s*(["'])([^"']+)\2/gi,
            (m: string, attr: string, quote: string, path: string) => {

                // 已经是绝对路径
                if (/^(https?|data|blob):/i.test(path)) return m

                let absoluteUrl = ''

                if (path.startsWith('//')) {
                    absoluteUrl = `${urlObj.protocol}${path}`
                } else if (path.startsWith('/')) {
                    absoluteUrl = `${origin}${path}`
                } else {
                    try {
                        absoluteUrl = new URL(path, basePath).href
                    } catch {
                        absoluteUrl = path
                    }
                }

                return `${attr}=${quote}${absoluteUrl}${quote}`
            }
        )
    } catch (err) {
        console.error("URL 解析失败:", err)
        return html
    }
}



/**
 * 将相对路径解析为绝对 URL
 * 支持以下所有情况：
 *   - 已有完整协议 https://...  → 原样返回
 *   - 协议相对路径 //xxx        → 补充协议
 *   - 根路径 /xxx               → origin + path
 *   - 相对路径 ./xxx 或 ../xxx  → 基于 basePath 解析
 *   - 无前缀相对路径 xxx        → 基于 basePath 解析
 * @param {string} url       需要解析的原始路径
 * @param {string} origin    协议+主机，例如 https://example.com
 * @param {string} basePath  当前页面完整 URL，用于计算相对路径基准
 * @returns {string}         绝对 URL
 */
export function resolveUrl(url: string, origin: string, basePath: string): string {
    if (!url) return url

    // 跳过特殊协议
    if (/^(data:|blob:|javascript:|mailto:|#)/i.test(url)) return url

    // 已经是绝对路径
    if (/^https?:\/\//i.test(url)) return url

    // 协议相对路径
    if (url.startsWith('//')) {
        const protocol = origin.match(/^(https?:)/i)?.[1] || 'https:'
        return protocol + url
    }

    try {
        // 根路径（从站点根目录开始）
        if (url.startsWith('/')) {
            return origin + url
        }

        // 相对路径（./xxx 或 ../xxx 或 直接 xxx）
        // URL 构造函数会自动处理 ./ 和 ../
        return new URL(url, basePath).href
    } catch (e) {
        // 解析失败时拼接兜底
        return origin + '/' + url.replace(/^\.\//, '')
    }
}

/**
 * 修复 HTML 中所有资源路径（src、href、CSS url(...)、srcset）
 * 相比已有的 fixResourceUrl，额外处理：
 *   1. CSS url(...) 内的路径
 *   2. <img srcset="..."> 多分辨率图片
 *   3. 内联 style 属性里的 url(...)
 *
 * @param {string} html      原始 HTML 文本
 * @param {string} origin    协议+主机，例如 https://example.com
 * @param {string} basePath  当前页面完整 URL
 * @returns {string}         替换后的 HTML 文本
 */
export function fixAllResourceUrls(html: string, origin: string, basePath: string): string {
    if (!html || !origin) return html

    // 1. src 和 href 属性
    html = html.replace(/(src|href)\s*=\s*(["'])([^"'>\s]+)\2/gi,
        (match: string, attr: string, quote: string, url: string) => {
            const resolved = resolveUrl(url, origin, basePath)
            return `${attr}=${quote}${resolved}${quote}`
        }
    )

    // 2. srcset 属性（格式：url1 1x, url2 2x 或 url1 100w, url2 200w）
    html = html.replace(/srcset\s*=\s*(["'])([^"']+)\1/gi,
        (match: string, quote: string, srcset: string) => {
            const fixed = srcset.split(',').map((part: string) => {
                const trimmed = part.trim()
                // srcset 每段格式：<url> <descriptor>
                const spaceIdx = trimmed.search(/\s/)
                if (spaceIdx === -1) {
                    // 没有描述符，整段都是 url
                    return resolveUrl(trimmed, origin, basePath)
                }
                const url = trimmed.slice(0, spaceIdx)
                const descriptor = trimmed.slice(spaceIdx)
                return resolveUrl(url, origin, basePath) + descriptor
            }).join(', ')
            return `srcset=${quote}${fixed}${quote}`
        }
    )

    // 3. CSS url(...) —— 包括 <style> 标签内和内联 style 属性内
    html = html.replace(/url\(\s*(["']?)([^)"']+)\1\s*\)/gi,
        (match: string, quote: string, url: string) => {
            const resolved = resolveUrl(url.trim(), origin, basePath)
            return `url(${quote}${resolved}${quote})`
        }
    )

    // 4. 内联 style 属性里的 background-image 等（已被上面的 url() 正则覆盖）
    // 无需额外处理

    return html
}

/**
 * 从原始 HTTP 报文头部提取指定 header 的值（大小写不敏感）
 * @param {string} rawHeaders  原始 headers 文本（多行）
 * @param {string} name        header 名称
 * @returns {string}
 */
export function getHeaderValue(rawHeaders: string, name: string): string {
    if (!rawHeaders) return ''
    const regex = new RegExp(`^${name}\\s*:\\s*(.+)$`, 'im')
    const match = rawHeaders.match(regex)
    return match ? match[1].trim() : ''
}

/**
 * 从原始 HTTP 请求报文第一行提取请求路径
 * 例如 "GET /api/user?id=1 HTTP/1.1" → "/api/user?id=1"
 * @param {string} rawRequest  原始请求报文
 * @returns {string}
 */
export function extractRequestPath(rawRequest: string): string {
    if (!rawRequest) return '/'
    const firstLine = rawRequest.split(/\r?\n/)[0] || ''
    // GET /path HTTP/1.1
    const match = firstLine.match(/^\s*\w+\s+(\/[^\s]*)/i)
    return match ? match[1] : '/'
}

/**
 * Replay 专用渲染入口
 * 负责：
 *   1. 从请求报文里提取 Host 和路径，拼成完整 baseUrl
 *   2. 判断内容类型（图片/HTML/JSON/文本）
 *   3. 调用 fixAllResourceUrls 替换所有资源路径
 *   4. 注入滚动条样式和宽松 CSP
 *
 * @param {string} rawResponse   完整 HTTP 响应报文（header + body）
 * @param {string} rawRequest    完整 HTTP 请求报文（用于提取 Host 和路径）
 * @param {boolean} isHttps      是否为 HTTPS 请求
 * @param {string} [emptyBodyHint] 空响应体时 iframe 里显示的占位文案（语言文案由调用方
 *                                 传入；不传/为空维持旧的空页行为）
 * @returns {string}             可直接写入 iframe srcdoc 的 HTML 字符串
 * @param {RenderImageOptions} [opts] 图片分支的补充入参（2026-12-06）：正文 base64 的权威来源 / 已解码文本的字节口径 / 失真提示文案
 */
export function buildReplayRenderHtml(rawResponse: string, rawRequest: string, isHttps: boolean, emptyBodyHint?: string, opts?: RenderImageOptions): string {
    if (!rawResponse) return ''

    // ── 1. 拆分响应 header / body ──────────────────────────────
    const sep = rawResponse.includes('\r\n\r\n') ? '\r\n\r\n' : '\n\n'
    const sepIdx = rawResponse.indexOf(sep)
    if (sepIdx === -1) return `<pre>${escapeHtml(rawResponse)}</pre>`

    const responseHeaders = rawResponse.substring(0, sepIdx)
    const body = rawResponse.substring(sepIdx + sep.length)

    // 空响应体（204/304、Content-Length:0、发送失败等）：有占位文案则显示，否则维持空页。
    // 2026-11-08：旧实现 JSON 分支 JSON.parse('') 抛异常被吞后输出空 <body>，用户看到"空白"。
    if (!body.trim()) {
        if (!emptyBodyHint) return ''
        return `<!DOCTYPE html><html><head><meta charset="utf-8"></head><body style="margin:0;padding:10px 14px;font-family:'JetBrains Mono','Consolas',monospace;font-size:12.5px;color:#6b7280;background:#1e1e1e;">${escapeHtml(emptyBodyHint)}</body></html>`
    }

    // ── 2. 提取 Content-Type ───────────────────────────────────
    const contentType = getHeaderValue(responseHeaders, 'Content-Type').toLowerCase()

    // ── 3. 从请求报文里提取 Host 和路径，拼完整 baseUrl ──────────
    const reqSep = rawRequest?.includes('\r\n\r\n') ? '\r\n\r\n' : '\n\n'
    const reqHeadersText = rawRequest
        ? rawRequest.substring(0, rawRequest.indexOf(reqSep))
        : ''

    const host = getHeaderValue(reqHeadersText, 'Host')
    const protocol = isHttps ? 'https:' : 'http:'
    const origin = host ? `${protocol}//${host}` : ''

    const requestPath = extractRequestPath(rawRequest)
    let basePath = ''
    if (origin) {
        try {
            const fullUrl = new URL(requestPath, origin)
            const pathname = fullUrl.pathname
            const dirPath = pathname.substring(0, pathname.lastIndexOf('/') + 1)
            basePath = `${origin}${dirPath}`
        } catch {
            basePath = origin + '/'
        }
    }

    // ── 4. 滚动条样式 ───────────────────────────────────────────
    const scrollbarStyle = `
<style>
  ::-webkit-scrollbar { width: 6px; height: 6px; }
  ::-webkit-scrollbar-track { background: #2b2b2b; }
  ::-webkit-scrollbar-thumb { background: #555; border-radius: 3px; }
  ::-webkit-scrollbar-thumb:hover { background: #888; }
  * { scrollbar-width: thin; scrollbar-color: #555 #2b2b2b; }
</style>`

    // ── 5. CSP ────────────────────────────────────────────────
    const cspMeta = `<meta http-equiv="Content-Security-Policy" content="default-src * 'unsafe-inline' 'unsafe-eval' data: blob:; script-src * 'unsafe-inline' 'unsafe-eval'; style-src * 'unsafe-inline'; img-src * data: blob:;">`

    // ── 6. 图片 ───────────────────────────────────────────────
    if (imageMimeTypeOf(contentType)) {
        // 2026-12-06：收口到 buildImageRenderHtml。旧实现把正文文本按 latin1 逐字符取低 8 位再拼 base64：
        // 文本一旦被按字符集解码过（显式编码 / 域名编码表会让二进制判定失效，图片字节变成 U+FFFD），
        // 拼出来的就是一张破图；现在优先用调用方给的原始正文字节，还原不了就给明确提示。
        return buildImageRenderHtml(contentType, body, opts)
    }

    // 无 Content-Type 时按 body 形态判型：{ / [ 开头按 JSON 展示（转义美化），否则才当 HTML。
    // 2026-11-08：旧实现无 CT 一律走 HTML 分支，JSON 里的 <script>/<!-- 被浏览器"吃掉"成空白。
    const bodyIsJson = contentType.includes('application/json')
        || (contentType === '' && /^\s*[\[{]/.test(body))

    // ── 7. HTML ───────────────────────────────────────────────
    if (contentType.includes('text/html') || (contentType === '' && !bodyIsJson)) {
        let fixedHtml = body.replace(/<meta[^>]+Content-Security-Policy[^>]*>/gi, '')

        const baseTag = basePath ? `<base href="${basePath}">` : ''

        if (fixedHtml.includes('<head>')) {
            fixedHtml = fixedHtml.replace('<head>', `<head>${cspMeta}${baseTag}${scrollbarStyle}`)
        } else if (fixedHtml.includes('<head ')) {
            fixedHtml = fixedHtml.replace(/<head\s/i, `<head ${cspMeta}${baseTag}${scrollbarStyle} `)
        } else {
            fixedHtml = `<head>${cspMeta}${baseTag}${scrollbarStyle}</head>` + fixedHtml
        }

        if (origin) {
            fixedHtml = fixAllResourceUrls(fixedHtml, origin, basePath || origin + '/')
        }

        return fixedHtml
    }

    // ── 8. JSON ───────────────────────────────────────────────
    if (bodyIsJson) {
        // 美化失败（截断/非标准 JSON）按原文转义回显，绝不静默输出空页
        let formatted = body
        try { formatted = JSON.stringify(JSON.parse(body), null, 2) } catch {}
        return `<!DOCTYPE html><html><head><meta charset="utf-8">${scrollbarStyle}
<style>body{margin:0;padding:10px 14px;font-family:'JetBrains Mono','Consolas',monospace;font-size:12.5px;line-height:1.6;color:#a9b7c6;background:#1e1e1e;white-space:pre-wrap;word-break:break-all;}</style>
</head><body>${formatted.replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;')}</body></html>`
    }

    // ── 9. 纯文本 ─────────────────────────────────────────────
    const escaped = body.replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;')
    return `<!DOCTYPE html><html><head><meta charset="utf-8">${scrollbarStyle}
<style>body{margin:0;padding:10px 14px;font-family:'JetBrains Mono','Consolas',monospace;font-size:12.5px;line-height:1.6;color:#a9b7c6;background:#1e1e1e;white-space:pre-wrap;word-break:break-all;}</style>
</head><body>${escaped}</body></html>`
}