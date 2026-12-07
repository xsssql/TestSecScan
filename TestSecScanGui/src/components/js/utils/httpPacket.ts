// ============================================================================
// httpPacket.ts —— 原始 HTTP 报文解析（2026-09-13 新增，供代码审计面板「重放」用）
// ============================================================================
// 背景：代码审计面板的 POC 报文是**原始文本**（AI 抓取的请求/响应），而「数据包重放」模块
// 的入口（ReplayModule.HttpReceivePacket → buildRawHttpRequest）需要结构化字段：
// Method / URL(路径) / Domain(host) / RequestHeadersRaw / RequestBody(base64) / TLS。
// 本文件把原始请求文本解析成这些字段（纯函数 + 单测）。
// ============================================================================

export interface ParsedHttpRequest {
  method: string
  path: string
  host: string
  proto: string
  headersRaw: string
  body: string
  bodyB64: string
}

/** 从 URL 提取 host:port（解析失败返回空串） */
export function hostOfUrl(rawUrl: string): string {
  const s = String(rawUrl || '').trim()
  if (!s) return ''
  try {
    return new URL(s).host
  } catch {
    // 无协议时补 http:// 再试
    try { return new URL('http://' + s).host } catch { return '' }
  }
}

/** 是否 https（依据 URL 协议；无协议按 http） */
export function isHttpsUrl(rawUrl: string): boolean {
  return /^https:\/\//i.test(String(rawUrl || '').trim())
}

/** 文本 → base64（UTF-8 安全；与 AiAgentPanel.sendExchangeToReplay 同款编码） */
export function textToBase64(text: string): string {
  const s = String(text || '')
  if (!s) return ''
  try {
    return btoa(unescape(encodeURIComponent(s)))
  } catch {
    return ''
  }
}

/**
 * 解析原始 HTTP 请求报文。
 * 结构：请求行 `METHOD path PROTO` → 头（到首个空行）→ 体（其余全部）。
 * 兼容 \r\n 与 \n；报文不完整（缺请求行/头）时尽量降级返回可用字段。
 */
export function parseRawHttpRequest(raw: string): ParsedHttpRequest {
  const out: ParsedHttpRequest = { method: 'GET', path: '/', host: '', proto: 'HTTP/1.1', headersRaw: '', body: '', bodyB64: '' }
  const text = String(raw || '').replace(/\r\n/g, '\n')
  if (!text.trim()) return out

  const lines = text.split('\n')
  // 1) 请求行
  const reqLine = lines[0] || ''
  const m = reqLine.match(/^([A-Za-z]+)\s+(\S+)\s*(HTTP\/[\d.]+)?/)
  if (m) {
    out.method = (m[1] || 'GET').toUpperCase()
    out.path = m[2] || '/'
    out.proto = m[3] || 'HTTP/1.1'
  }
  // 2) 头 + 体（首个空行分隔）
  let idx = 1
  const headerLines: string[] = []
  for (; idx < lines.length; idx++) {
    const l = lines[idx]
    if (l.trim() === '') { idx++; break }
    headerLines.push(l)
  }
  out.headersRaw = headerLines.join('\r\n')
  if (out.headersRaw) out.headersRaw += '\r\n'

  const hostLine = headerLines.find(l => /^host\s*:/i.test(l))
  if (hostLine) out.host = hostLine.slice(hostLine.indexOf(':') + 1).trim()

  out.body = lines.slice(idx).join('\n')
  out.bodyB64 = textToBase64(out.body)
  return out
}
