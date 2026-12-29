/* packetCodec.worker.ts —— 报文编解码后台线程（2026-10-21）
 *
 * 用户要求：报文必须完整（用于发送验证），不能截断；界面不能卡死。
 * 因此把 base64 解码、二进制判断、字符集探测、TextDecoder 解码全部放到渲染进程的
 * Web Worker 里。主线程只负责把结果交给 CodeMirror（大文本再做分块插入）。
 *
 * 返回：
 *   { id, ok:true, text, binary, charset, totalBytes, bytes: ArrayBuffer }
 *   bytes 通过 transferable 零拷贝回主线程（请求发送/Hex 可直接复用）。
 *
 * 字符集优先级与主线程链路一致（2026-11-25 起五档，见 packetCharset.resolvePacketCharset）：
 *   本包本侧显式编码 > 用户显式设置(设置>页面编码) > HTTP 头 charset > HTML meta
 *   > 域名表(编码链在主线程算好后作为 encoding 传入) > chardet(jschardet, 64KB 样本) > UTF-8 > latin1。
 *
 * 显式编码覆盖二进制判定（2026-11-25）：调用方显式传了具体编码（UTF-8/GB2312…）时，
 * 即使 looksBinary 为真也按该编码解码；显式传"二进制"则强制 latin1 直显。
 */

import jschardet from 'jschardet'
import { buildReplayRenderHtml, bodyOffsetOfBytes, bytesToBase64Chunked } from '../components/js/htmlProcessor.ts'
import type { RenderImageOptions } from '../components/js/htmlProcessor.ts'

interface DecodeRequest {
  id: number
  kind: 'decode'
  b64: string
  /** 设置 > 页面编码：'Auto' 或具体编码名 */
  encoding: string
  header?: string
  /** 本包本侧显式选了 Latin1 族编码 ⇒ 1 字节 = 1 字符无损直显（2026-12-27；判定在主线程 isRawLatin1Charset） */
  rawLatin1?: boolean
}

const ctx = self as unknown as Worker

function b64ToBytes(b64: string): Uint8Array {
  const binary = atob(b64)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
  return bytes
}

/** latin1（1 字节=1 字符）；8KB 分块，避免逐字符拼接 */
function bytesToLatin1(bytes: Uint8Array): string {
  const CHUNK = 8192
  const parts: string[] = []
  for (let i = 0; i < bytes.length; i += CHUNK) {
    const sub = bytes.subarray(i, Math.min(i + CHUNK, bytes.length))
    parts.push(String.fromCharCode.apply(null, sub as unknown as number[]))
  }
  return parts.join('')
}

/** 返回正文起始下标；没有分隔符返回 -1（CRLFCRLF / LFLF） */
function findHeaderEnd(bytes: Uint8Array): number {
  let lfEnd = -1
  for (let i = 0; i < bytes.length; i++) {
    if (bytes[i] !== 10) continue
    if (bytes[i - 1] === 13 && bytes[i + 1] === 13 && bytes[i + 2] === 10) return i + 3
    if (lfEnd === -1 && bytes[i + 1] === 10) lfEnd = i + 2
  }
  return lfEnd
}

/**
 * 原始报文字节 → 正文 base64（渲染的图片分支取正文字节用）；没有头体分隔符返回空串。
 * 2026-12-06：decodeCore 拿到具体编码（显式编码 / 域名编码表兜底）时会跳过二进制判定按文本解码，
 * 图片字节变成 U+FFFD 后就还原不回来；原始字节在 render / renderText 两个分支里本来就有，按需切给构建器。
 */
function bodyBase64OfBytes(bytes: Uint8Array): string {
  const off = bodyOffsetOfBytes(bytes)
  return off < 0 ? '' : bytesToBase64Chunked(bytes.subarray(off))
}

/**
 * 二进制包判定 —— 与 `components/js/utils/packetCharset.ts` 的 `looksBinary` **必须同口径**
 * （Worker 跑在独立线程，拿不到主线程的 `pageEncoding` ref；这段纯函数逻辑在这里镜像一份）。
 *
 * 2026-11-25 修订：旧实现见到 `octet-stream|zip` 就无条件判二进制。内网文件服务常把
 * `.xlsx/.docx/.zip` 这类（本身就是 zip 容器）回成 `application/octet-stream`，
 * 于是连**文本下载**也被 latin1 摊成乱码，且「设置>页面编码」完全无效（二进制分支不吃编码）。
 * 现口径：强类型二进制 → 二进制；明确文本类型 → 文本；其余交给字节形态 + 压缩包魔数。
 */
function looksBinary(bytes: Uint8Array, header: string): boolean {
  const m = header.match(/^Content-Type:\s*([^\r\n]+)/im)
  const ct = m ? m[1].split(';')[0].trim().toLowerCase() : ''

  if (/^(image|audio|video|font)\//.test(ct)) return true
  if (/^(application\/(pdf|wasm|x-shockwave-flash|vnd\.android\.package-archive|x-msdownload|x-msdos-program|x-executable|x-sharedlib|x-object|x-elf|vnd\.microsoft\.portable-executable|x-7z-compressed|x-rar-compressed|x-bzip2|x-xz|x-tar|gzip|x-gzip))/i.test(ct)) return true
  if (/^(text\/|application\/(json|xml|javascript|ecmascript|x-javascript|x-www-form-urlencoded|soap\+xml|sql|x-ndjson|graphql|ld\+json|rss\+xml|atom\+xml|x-httpd-php|x-sh|yaml|x-yaml))/i.test(ct)) return false

  if (bytes.length >= 4) {
    if (bytes[0] === 0x50 && bytes[1] === 0x4b && (bytes[2] === 0x03 || bytes[2] === 0x05 || bytes[2] === 0x07)) return true
    if (bytes[0] === 0x1f && bytes[1] === 0x8b) return true
    if (bytes[0] === 0x42 && bytes[1] === 0x5a && bytes[2] === 0x68) return true
    if (bytes[0] === 0xfd && bytes[1] === 0x37 && bytes[2] === 0x7a && bytes[3] === 0x58) return true
    if (bytes[0] === 0x37 && bytes[1] === 0x7a && bytes[2] === 0xbc && bytes[3] === 0xaf) return true
    if (bytes[0] === 0x52 && bytes[1] === 0x61 && bytes[2] === 0x72 && bytes[3] === 0x21) return true
    if (bytes[0] === 0x25 && bytes[1] === 0x50 && bytes[2] === 0x44 && bytes[3] === 0x46) return true
    if (bytes[0] === 0x00 && bytes[1] === 0x61 && bytes[2] === 0x73 && bytes[3] === 0x6d) return true
  }

  const n = Math.min(bytes.length, 4096)
  if (n === 0) return false
  let ctrl = 0
  for (let i = 0; i < n; i++) {
    const b = bytes[i]
    if (b === 0) return true
    if (b < 9 || (b > 13 && b < 32)) ctrl++
  }
  return ctrl / n > 0.1
}

/** 显式选择是否是"能用来解文本的具体字符集"（Auto/空/二进制 都不算） */
function charsetForTextDecode(cs: string): string {
  const c = String(cs || '').trim()
  if (!c || /^auto$/i.test(c) || /^(binary|bin|octet-stream)$/i.test(c) || c === '二进制') return ''
  return c
}

/** 显式选择是否表示"强制二进制（latin1 字节直显）" */
function isBinaryChoice(cs: string): boolean {
  const c = String(cs || '').trim()
  return /^(binary|bin|octet-stream)$/i.test(c) || c === '二进制'
}

/** chardet/浏览器习惯的编码名 → TextDecoder label */
function normalizeLabel(name: string): string {
  const n = String(name || '').trim().toLowerCase()
  if (!n) return ''
  if (n === 'gb2312' || n === 'gbk') return 'gbk'
  if (n === 'gb18030') return 'gb18030'
  if (n === 'utf8' || n === 'utf-8') return 'utf-8'
  if (n === 'iso-8859-1' || n === 'latin1' || n === 'latin-1' || n === 'ascii' || n === 'us-ascii') return 'windows-1252'
  if (n === 'big5' || n === 'big5-hkscs') return 'big5'
  if (n === 'shift_jis' || n === 'shift-jis' || n === 'sjis') return 'shift_jis'
  if (n === 'euc-kr' || n === 'euckr') return 'euc-kr'
  if (n === 'utf-16le' || n === 'utf-16be') return n
  return n
}

function decodeBytes(bytes: Uint8Array, label: string): string {
  try {
    return new TextDecoder(label, { fatal: false }).decode(bytes)
  } catch { /* 不支持的 label → 继续兜底 */ }
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes)
  } catch { /* 非 UTF-8 → latin1 */ }
  return bytesToLatin1(bytes)
}

function isBase64Loose(s: string): boolean {
  let chars = 0, pad = 0
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i)
    if (c === 10 || c === 13 || c === 32 || c === 9) continue
    if (c === 61) { if (++pad > 2) return false; continue }
    if (pad > 0) return false
    if (!((c >= 65 && c <= 90) || (c >= 97 && c <= 122) || (c >= 48 && c <= 57) || c === 43 || c === 47)) return false
    chars++
  }
  return chars > 0 && chars % 4 === 0
}

function parseHexString(s: string): Uint8Array | null {
  let nonWs = 0
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i)
    if (c === 32 || c === 9 || c === 10 || c === 13) continue
    if (!((c >= 48 && c <= 57) || (c >= 65 && c <= 70) || (c >= 97 && c <= 102))) return null
    nonWs++
  }
  if (nonWs === 0 || nonWs % 2 !== 0) return null
  const arr = new Uint8Array(nonWs / 2)
  let nibble = -1, out = 0
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i)
    if (c === 32 || c === 9 || c === 10 || c === 13) continue
    const v = c <= 57 ? c - 48 : (c <= 70 ? c - 55 : c - 87)
    if (nibble < 0) nibble = v
    else { arr[out++] = (nibble << 4) | v; nibble = -1 }
  }
  return arr
}

/** HexEditor 的 rawText → 字节：base64 > hex > latin1；大文本在 Worker 里完成，避免主线程解析 */
function parseTextToBytes(text: string): Uint8Array {
  let s = String(text || '')
  let start = 0, end = s.length
  while (start < end && s.charCodeAt(start) <= 32) start++
  while (end > start && s.charCodeAt(end - 1) <= 32) end--
  if (start > 0 || end < s.length) s = s.slice(start, end)
  if (!s) return new Uint8Array(0)
  if (isBase64Loose(s)) {
    try {
      const binary = atob(s)
      const arr = new Uint8Array(binary.length)
      for (let i = 0; i < binary.length; i++) arr[i] = binary.charCodeAt(i)
      return arr
    } catch { /* 落 hex/latin1 */ }
  }
  const hex = parseHexString(s)
  if (hex) return hex
  const arr = new Uint8Array(s.length)
  for (let i = 0; i < s.length; i++) arr[i] = s.charCodeAt(i) & 0xFF
  return arr
}

function resolveEncoding(explicit: string, headerText: string, bytes: Uint8Array): string {
  const e = normalizeLabel(explicit)
  if (e && e !== 'auto') return e

  const hc = headerText.match(/charset=([\w-]+)/i)?.[1]
  if (hc) return normalizeLabel(hc)

  const head = bytesToLatin1(bytes.subarray(0, 40960))
  const mc = head.match(/<meta[^>]*charset=["']?([\w-]+)/i)?.[1]
  if (mc) return normalizeLabel(mc)

  try {
    // jschardet 需要 binary string（不是 Uint8Array/Buffer）；只喂 64KB 样本
    const sample = bytesToLatin1(bytes.subarray(0, Math.min(65536, bytes.length)))
    const r: any = (jschardet as any).detect(sample)
    const label = normalizeLabel(r?.encoding || '')
    // 纯 ASCII 的 latin1 猜测属于"无信息"，交给 UTF-8 兜底
    if (label && label !== 'windows-1252' && (r?.confidence ?? 0) > 0.6) return label
  } catch { /* 探测失败 → UTF-8 */ }
  return 'utf-8'
}

interface DecodeBytesRequest {
  id: number
  kind: 'decodeBytes'
  bytes: ArrayBuffer
  encoding: string
  header?: string
  /** 同 DecodeRequest.rawLatin1 */
  rawLatin1?: boolean
}

interface RenderRequest {
  id: number
  kind: 'render'
  side: 'request' | 'response'
  requestB64?: string
  responseB64?: string
  encoding: string
  /** 请求/响应各自的实际编码（含域名表兜底；空则用 encoding） */
  requestEncoding?: string
  responseEncoding?: string
  isHttps: boolean
  /** 空响应体占位文案（调用方传语言文案；空=维持空页） */
  emptyBodyHint?: string
  /** 图片字节无法还原时的提示（语言文案由调用方传入：Worker 线程里没有翻译器） */
  imageLossyHint?: string
}

interface RenderTextRequest {
  id: number
  kind: 'renderText'
  side: 'request' | 'response'
  rawRequest: string
  rawResponse: string
  isHttps: boolean
  /** 空响应体占位文案（调用方传语言文案；空=维持空页） */
  emptyBodyHint?: string
  /**
   * 2026-12-06：某一侧的原文是 base64 时，把**原始报文**放在这里（非空即生效，对应的 raw* 可留空）——
   * Worker 在渲染请求里顺带解码，并保留原始字节给图片分支（文本可能已被按字符集解码，不再是
   * 1 字符 = 1 字节）。主线程不必为「先解一次再传文本」多拷贝一份大字符串。
   */
  requestB64?: string
  responseB64?: string
  /** 分侧编码（与 render 请求同义；空 = Auto） */
  requestEncoding?: string
  responseEncoding?: string
  /** 图片字节无法还原时的提示（语言文案由调用方传入：Worker 线程里没有翻译器） */
  imageLossyHint?: string
}

interface TextToBytesRequest {
  id: number
  kind: 'textToBytes'
  text: string
}

type CodecRequest = DecodeRequest | DecodeBytesRequest | RenderRequest | RenderTextRequest | TextToBytesRequest

interface DecodeCoreResult {
  text: string
  binary: boolean
  charset: string
  totalBytes: number
}

function decodeCore(bytes: Uint8Array, encoding: string, headerOverride?: string, rawLatin1: boolean = false): DecodeCoreResult {
  const totalBytes = bytes.length
  const headerEnd = findHeaderEnd(bytes)
  let headerText = ''
  let bodyBytes = bytes
  let sep = ''
  if (headerEnd >= 0) {
    const lflf = headerEnd >= 2 && bytes[headerEnd - 2] === 10 && bytes[headerEnd - 1] === 10
    const sepLen = lflf ? 2 : 4
    headerText = bytesToLatin1(bytes.subarray(0, headerEnd - sepLen))
    sep = lflf ? '\n\n' : '\r\n\r\n'
    bodyBytes = bytes.subarray(headerEnd)
  } else {
    headerText = bytesToLatin1(bytes.subarray(0, Math.min(65536, bytes.length)))
  }
  const header = headerOverride !== undefined ? headerOverride : headerText
  // 显式编码覆盖二进制判定（2026-11-25）：
  //   调用方显式给了具体编码 ⇒ 用户已明确"按这个字符集解"，不再走字节直显；
  //   显式给了"二进制" ⇒ 强制字节直显。
  const explicitText = charsetForTextDecode(encoding)
  // 只有"本包本侧显式选了二进制"才无条件强制；编码链传来的 'Auto'/具体编码不强制。
  const forceBinary = isBinaryChoice(encoding as string)
  const binary = forceBinary || (!explicitText && looksBinary(bytes, header))

  if (binary) {
    // 二进制：1 字节=1 字符完整直显（不截断），Hex/原始字节也完整带回
    return { text: bytesToLatin1(bytes), binary: true, charset: '', totalBytes }
  }
  // 显式 Latin1 族：同样 1 字节 = 1 字符无损直显，只是胶囊上仍显示用户选的编码（LATIN1）
  if (rawLatin1) {
    return { text: bytesToLatin1(bytes), binary: true, charset: 'LATIN1', totalBytes }
  }
  // 显式编码直接生效（resolveEncoding 里以 explicit 优先，这里传原文即可）
  const label = resolveEncoding(encoding, headerText, bytes)
  const bodyText = decodeBytes(bodyBytes, label)
  return {
    text: headerEnd >= 0 ? headerText + sep + bodyText : bodyText,
    binary: false,
    charset: label === 'windows-1252' && !/charset|latin1|iso-8859-1/i.test(headerText)
      ? 'AUTO'
      : label.toUpperCase(),
    totalBytes,
  }
}

ctx.onmessage = (e: MessageEvent<CodecRequest>) => {
  const req = e.data
  if (!req) return
  try {
    if (req.kind === 'render') {
      // 两侧编码可能不同（请求 GBK / 响应 UTF-8 之类）：优先用调用方按域名表算好的分侧编码。
      const reqEnc = req.requestEncoding || req.encoding
      const resEnc = req.responseEncoding || req.encoding
      const reqBytes = req.requestB64 ? b64ToBytes(req.requestB64) : null
      const resBytes = req.responseB64 ? b64ToBytes(req.responseB64) : null
      const reqText = reqBytes ? decodeCore(reqBytes, reqEnc).text : ''
      // 2026-12-06：图片分支要用**原始正文字节**（见 bodyBase64OfBytes），原始字节在这里就有，按需切给构建器。
      const imageOpts: RenderImageOptions = { lossyHint: req.imageLossyHint }
      let html = ''
      if (req.side === 'request') {
        html = buildReplayRenderHtml(reqText, reqText, !!req.isHttps, req.emptyBodyHint,
          { ...imageOpts, bodyBase64: () => (reqBytes ? bodyBase64OfBytes(reqBytes) : '') })
      } else {
        const resText = resBytes ? decodeCore(resBytes, resEnc).text : ''
        html = buildReplayRenderHtml(resText, reqText, !!req.isHttps, req.emptyBodyHint,
          { ...imageOpts, bodyBase64: () => (resBytes ? bodyBase64OfBytes(resBytes) : '') })
      }
      ;(ctx as any).postMessage({ id: req.id, ok: true, html })
      return
    }
    if (req.kind === 'renderText') {
      // 2026-12-06：某一侧带了 base64 原文（requestB64 / responseB64 非空）就在这里解码 —— 与 render 分支
      // 同一套 decodeCore，原始字节同时留给图片分支；该侧没带 base64 时用 rawRequest / rawResponse 的明文。
      const reqBytes = req.requestB64 ? b64ToBytes(req.requestB64) : null
      const resBytes = req.responseB64 ? b64ToBytes(req.responseB64) : null
      const reqText = reqBytes ? decodeCore(reqBytes, req.requestEncoding || 'Auto').text : (req.rawRequest || '')
      const resText = resBytes ? decodeCore(resBytes, req.responseEncoding || 'Auto').text : (req.rawResponse || '')
      const imageOpts: RenderImageOptions = { lossyHint: req.imageLossyHint }
      const html = req.side === 'request'
        ? buildReplayRenderHtml(reqText, reqText, !!req.isHttps, req.emptyBodyHint,
            { ...imageOpts, bodyBase64: () => (reqBytes ? bodyBase64OfBytes(reqBytes) : '') })
        : buildReplayRenderHtml(resText, reqText, !!req.isHttps, req.emptyBodyHint,
            { ...imageOpts, bodyBase64: () => (resBytes ? bodyBase64OfBytes(resBytes) : '') })
      ;(ctx as any).postMessage({ id: req.id, ok: true, html })
      return
    }
    if (req.kind === 'textToBytes') {
      const bytes = parseTextToBytes(req.text)
      const buf = bytes.buffer
      ;(ctx as any).postMessage(
        { id: req.id, ok: true, text: '', binary: false, charset: '', totalBytes: bytes.length, bytes: buf },
        [buf],
      )
      return
    }

    let bytes: Uint8Array
    if (req.kind === 'decode') {
      bytes = b64ToBytes(req.b64 || '')
    } else if (req.kind === 'decodeBytes') {
      bytes = new Uint8Array(req.bytes)
    } else {
      return
    }
    // rawLatin1：本包本侧显式选了 Latin1 族（判定在主线程 packetCharset.isRawLatin1Charset，这里只执行）
    const result = decodeCore(bytes, req.encoding, req.header, req.rawLatin1 === true)
    const buf = bytes.buffer
    ;(ctx as any).postMessage(
      { id: req.id, ok: true, ...result, bytes: buf },
      [buf],
    )
  } catch (err: any) {
    ;(ctx as any).postMessage({ id: req.id, ok: false, error: err?.message || String(err) })
  }
}
