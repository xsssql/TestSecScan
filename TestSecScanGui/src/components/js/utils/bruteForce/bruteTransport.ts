/**
 * bruteForce/bruteTransport.ts —— 「本机直发」通道（2026-10-05 新增）
 *
 * 节点模式（httpBrute）是主路径；本文件是**没选扫描节点时的兜底通道**：
 * 走 Electron 主进程的 `window.api.httpRequest`（复用「数据包重放」同一 IPC），
 * 支持代理与忽略证书；**不跟随重定向**（跟随由引擎按 Location 重新构造报文完成，
 * 这样两条通道的"自动重定向"语义一致，也能记录重定向次数）。
 *
 * 这里只做"把一段报文发出去并解析回包"，不碰界面；纯发送层，便于模块与单测复用。
 */
import { parseRequestTarget, normalizeConnectHost, headerValue, latin1Bytes } from './bruteTemplate.ts'
import type { SendOutcome, SendRequest } from './bruteEngine.ts'

/** 本机直发单次请求超时（主进程侧也有兜底） */
const LOCAL_TIMEOUT_MS = 30000

/** base64 → 字节 */
function b64ToBytes(b64: string): Uint8Array {
    if (!b64) return new Uint8Array(0)
    try {
        const bin = atob(b64)
        const out = new Uint8Array(bin.length)
        for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
        return out
    } catch {
        return new Uint8Array(0)
    }
}

/** 按报文声明的字符集解码 body（GBK 等由 Chromium 的 TextDecoder 支持；失败回退 UTF-8） */
export function decodeBodyText(bytes: Uint8Array, charset = 'utf-8'): string {
    if (!bytes || bytes.length === 0) return ''
    const cs = (charset || '').trim().toLowerCase().replace(/^["']|["']$/g, '') || 'utf-8'
    try {
        return new TextDecoder(cs).decode(bytes)
    } catch {
        try { return new TextDecoder('utf-8').decode(bytes) } catch { return '' }
    }
}

/** base64 body → 文本（节点回包里的 ResponseBody 是 base64 字节） */
export function decodeBodyBase64(b64: string, charset = 'utf-8'): string {
    return decodeBodyText(b64ToBytes(b64), charset)
}

/** 从响应头里取 charset */
export function charsetOf(rawHeaders: string): string {
    const ct = headerValue(rawHeaders, 'content-type')
    const m = ct.match(/charset\s*=\s*([\w-]+)/i)
    return m ? m[1] : 'utf-8'
}

/** 从状态行里取状态码（回包没给数值时兜底） */
export function statusCodeOf(statusLine: string): number {
    const m = String(statusLine || '').match(/\s(\d{3})\s?/)
    return m ? Number(m[1]) : 0
}

/**
 * 给发送加**硬超时**：本机 IPC / 节点回包任何一层"永不返回"都会让 worker 永久停在 await 上，
 * 线程数被耗尽后整个爆破就静止（界面表现为进度条不动、状态还是"爆破中"）。
 * 超时按网络错误处理（可被"网络错误重试次数"重试）。
 */
export function withTimeout(p: Promise<SendOutcome>, ms: number, onTimeout: () => SendOutcome): Promise<SendOutcome> {
    let timer: any = 0
    const guard = new Promise<SendOutcome>((resolve) => {
        timer = setTimeout(() => resolve(onTimeout()), ms)
    })
    return Promise.race([p, guard]).finally(() => { if (timer) clearTimeout(timer) })
}

function errOutcome(msg: string): SendOutcome {
    return { ok: false, statusCode: 0, statusLine: '', rawHeaders: '', bodyText: '', responseText: '', error: msg }
}

/**
 * 发出一条原始报文（本机直发）。
 * @param req      引擎给出的待发报文（含跟随重定向后重建的报文）
 * @param fallbackHttps 报文里既无绝对 URL、Host 头也没带协议时的协议判断
 * @param proxyUrl 全局出口代理（设置 > 基础设置 > 全局出口代理，2026-11-01 前叫安全测试代理地址；空则直连）
 * @param targetHostOverride 本步骤「真实连接地址」覆写（2026-12-03，host[:port]；Host 头篡改
 *   验证场景下报文 Host 头与连接地址允许不同 —— 非空时 TCP 连它，报文 Host 原样发出）；
 *   空 = 按报文 Host 头/绝对 URL 解析（旧行为）
 */
export async function sendLocalRequest(req: SendRequest, fallbackHttps = false, proxyUrl = '', targetHostOverride = ''): Promise<SendOutcome> {
    const text = req.requestText
    const target = parseRequestTarget(text, fallbackHttps)
    if (!target.host) return errOutcome('no host in request')
    const connectTarget: string = normalizeConnectHost(targetHostOverride) || target.connectHost
    if (!connectTarget) return errOutcome('no host in request')

    const api: any = (globalThis as any).window?.api
    if (!api?.httpRequest) return errOutcome('http API unavailable')

    let binary = ''
    // 二进制包（2026-10-09）：报文本体就是 latin1 字节透明文本，必须逐字符取低 8 位；
    // 走 TextEncoder 会把 0x80-0xFF 按 UTF-8 重编码（1 字节变 2 字节），上传的文件直接废掉。
    const bytes = req.binary ? latin1Bytes(text) : new TextEncoder().encode(text)
    for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i])
    const rawBase64 = btoa(binary)

    try {
        const res: any = await api.httpRequest({
            rawBase64,
            targetHost: connectTarget,
            isHttps: target.isHttps,
            proxyUrl,
            timeoutMs: LOCAL_TIMEOUT_MS,
            ignoreCertErrors: true,
        })
        if (!res) return errOutcome('no response')
        if (!res.success) return errOutcome(res.error || 'request failed')
        const rawHeaders = res.rawHeaders || ''
        const body = decodeBodyText(b64ToBytes(res.bodyBase64 || ''), charsetOf(rawHeaders))
        const statusLine = res.statusLine || ''
        return {
            ok: true,
            statusCode: Number(res.statusCode) || statusCodeOf(statusLine),
            statusLine,
            rawHeaders,
            bodyText: body,
            responseText: `${statusLine}\r\n${rawHeaders}\r\n\r\n${body}`,
            location: headerValue(rawHeaders, 'location'),
        }
    } catch (e: any) {
        return errOutcome(e?.message || String(e))
    }
}
