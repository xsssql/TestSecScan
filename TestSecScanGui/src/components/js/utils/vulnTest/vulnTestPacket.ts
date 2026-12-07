/**
 * 文件名: vulnTest/vulnTestPacket.ts
 * 功能: 「测试验证」面板的**报文纯函数**（2026-11-10，详见 CLAUDE.md 3.1045）
 *
 * 为什么单独一个 `.ts`：这些都是**协议文本处理**不是界面文案——
 * 默认请求包、Host 头识别/改写、原始报文 → RequestConfig 解析、响应取体，
 * 抽成纯函数才能被 node 单测钉住（内联在 .vue 里就只能测源码字符串）。
 */

/** 「测试验证」的默认请求包：指向 127.0.0.1（用户需求：请求包/返回包要有默认数据包，Host 为 127.0.0.1） */
export const DEFAULT_VULN_TEST_PACKET: string =
    'GET / HTTP/1.1\r\n' +
    'Host: 127.0.0.1\r\n' +
    'User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64)\r\n' +
    'Accept: */*\r\n' +
    'Connection: close\r\n' +
    '\r\n'

/**
 * 从原始请求报文里识别 Host 头的值（大小写不敏感；找不到返回空串）。
 * 用于工具栏"请求主机"胶囊的自动识别（双击可直接编辑）。
 */
export function parseHostFromRaw(raw: string): string {
    const lines = String(raw || '').split(/\r?\n/)
    // 跳过请求行，只扫头部区（空行即头结束）
    for (let i = 1; i < lines.length; i++) {
        const line = lines[i]
        if (!line.trim()) break
        const m = /^host[ \t]*:[ \t]*(.+)[ \t]*$/i.exec(line)
        if (m) return m[1].trim()
    }
    return ''
}

/**
 * 把原始请求报文里的 Host 头改成 `host`（已有则原位替换，没有则插到请求行之后）。
 * 返回新报文；`raw` 为空时原样返回（没有请求行可插）。
 * Host 大小写不敏感匹配，但替换时保留原行的写法前缀（"Host:"），只换值。
 */
export function applyHostToRaw(raw: string, host: string): string {
    const text = String(raw || '')
    if (!text.trim() || !String(host || '').trim()) return text
    const lines = text.split(/\r?\n/)
    // 识别行结束符风格：原文里有 CRLF 就整体用 CRLF 重组，否则 LF
    const eol = /\r\n/.test(text) ? '\r\n' : '\n'
    let replaced = false
    for (let i = 1; i < lines.length; i++) {
        if (!lines[i].trim()) break // 进了 body 区
        if (/^host[ \t]*:/i.test(lines[i])) {
            const colon = lines[i].indexOf(':')
            lines[i] = lines[i].slice(0, colon + 1) + ' ' + String(host).trim()
            replaced = true
            break
        }
    }
    if (!replaced) {
        // 没有 Host 头：插到请求行之后（index 1）
        lines.splice(1, 0, 'Host: ' + String(host).trim())
    }
    return lines.join(eol)
}

/** parseRawToRequestConfig 的返回形态（与 yaml 模板 RequestConfig 字段对齐） */
export interface VulnTestRequestConfig {
    Method: string
    Url: string
    Headers: string
    PostData: string
}

/**
 * 把编辑器里的原始请求报文解析成 yaml 模板的 RequestConfig 形态。
 * 用途：模板**没有配置请求步骤**（RequestConfigs 为空）时，用户在请求包框里手敲的报文
 * 就是唯一的执行依据——运行前用它合成一步请求，否则扫描节点按"没有配置请求步骤"直接失败
 * （实测症状：运行失败 / HTTP 请求数 0）。
 */
export function parseRawToRequestConfig(raw: string): VulnTestRequestConfig | null {
    const text = String(raw || '').replace(/\r\n/g, '\n')
    if (!text.trim()) return null
    const lines = text.split('\n')
    // 请求行：METHOD /path HTTP/x
    const first = lines[0].trim()
    const reqLine = /^([A-Za-z]+)[ \t]+(\S+)(?:[ \t]+HTTP\/[\d.]+)?[ \t]*$/.exec(first)
    if (!reqLine) return null
    const headers: string[] = []
    let bodyAt = -1
    for (let i = 1; i < lines.length; i++) {
        if (!lines[i].trim()) { bodyAt = i + 1; break }
        headers.push(lines[i].trim())
    }
    const postData = bodyAt >= 0 ? lines.slice(bodyAt).join('\n') : ''
    return {
        Method: reqLine[1].toUpperCase(),
        Url: reqLine[2],
        Headers: headers.join('\n'),
        PostData: postData,
    }
}

/**
 * 从原始响应报文里取**响应体**（供「渲染」预览）。
 * 自动剥头部（首个空行之后）；声明 chunked 时按 chunk 解码（对齐 ReplayHTTP 的 chunk 处理）。
 * 非 HTTP 形态（没有头体分隔）时原样返回。
 */
export function extractResponseBody(rawResponse: string): string {
    const text = String(rawResponse || '')
    if (!text.trim()) return ''
    // 头体分隔：优先 CRLF CRLF，退而 LF LF
    const atCrlf = text.indexOf('\r\n\r\n')
    const atLf = text.indexOf('\n\n')
    let headers = ''
    let body = ''
    if (atCrlf >= 0 && (atLf < 0 || atCrlf <= atLf)) {
        headers = text.slice(0, atCrlf)
        body = text.slice(atCrlf + 4)
    } else if (atLf >= 0) {
        headers = text.slice(0, atLf)
        body = text.slice(atLf + 2)
    } else {
        return text // 没有头体分隔：整段当体（可能是纯 JSON 文本）
    }
    if (/transfer-encoding:[ \t]*chunked/i.test(headers)) {
        return dechunkBody(body)
    }
    return body
}

/** chunked 响应体解码：size 行十六进制 → 按**字节数**取分块 → 跳过分块后的换行（预览用文本口径） */
function dechunkBody(body: string): string {
    const data = body.replace(/\r\n/g, '\n')
    const out: string[] = []
    let i = 0
    while (i < data.length) {
        const nl = data.indexOf('\n', i)
        if (nl === -1) break
        const sizeLine = data.slice(i, nl).trim()
        if (!sizeLine) { i = nl + 1; continue }
        const size = parseInt(sizeLine, 16)
        if (isNaN(size) || size <= 0) break
        out.push(data.substr(nl + 1, size))
        i = nl + 1 + size
        if (data.slice(i, i + 1) === '\n') i += 1 // 跳过分块尾的 CRLF（已归一为 LF）
    }
    return out.join('')
}
