/* packetCodecClient.ts —— 报文编解码 Worker 客户端（2026-10-21）
 *
 * 主线程只发 base64 + 编码设置，Worker 完成：
 *   base64 → 字节、二进制判断、字符集探测、TextDecoder 解码。
 * 大报文不再占用渲染线程；返回 bytes 用 transferable 零拷贝。
 *
 * 失败/环境不支持 Worker 时回退到 packetCharset.decodePacketToText（完整解码，不截断）。
 */
import { decodePacketToText, resolveDisplayEncoding, isBinaryCharset, charsetForTextDecode, packetBodyBase64, isRawLatin1Charset } from './packetCharset.ts'
import { isBase64Text } from './base64Text.ts'
import { AutoToDecode } from '@/components/js/tools'
import { buildReplayRenderHtml } from '@/components/js/htmlProcessor'
import type { RenderImageOptions } from '@/components/js/htmlProcessor'
// Vite 的 ?worker 产物默认是 classic worker（IIFE），Electron file:// 下比 module worker 更稳
import PacketCodecWorker from '../../../workers/packetCodec.worker.ts?worker'

export interface WorkerDecodeResult {
  text: string
  binary: boolean
  charset: string
  totalBytes: number
  bytes: Uint8Array
}

export interface WorkerRenderResult {
  html: string
}

interface Pending {
  resolve: (r: any) => void
  reject: (e: Error) => void
  timer: ReturnType<typeof setTimeout>
}

let worker: Worker | null = null
let seq = 0
const pending = new Map<number, Pending>()
let workerBroken = false
let inlineWorker = false

/**
 * 打包 Worker 无法创建时的 Blob Worker 兜底（不依赖 Vite 产物 URL）。
 * 只实现解码/字节解析；render 由调用方回退主线程构建。
 */
function createInlineWorker(): Worker | null {
  try {
    const src = `
self.onmessage = function (e) {
  var req = e.data || {};
  try {
    function latin1(bytes) {
      var parts = [], CH = 8192;
      for (var i = 0; i < bytes.length; i += CH) {
        parts.push(String.fromCharCode.apply(null, bytes.subarray(i, Math.min(i + CH, bytes.length))));
      }
      return parts.join('');
    }
    if (req.kind === 'decode' || req.kind === 'decodeBytes') {
      var bytes;
      if (req.kind === 'decode') {
        var bin = atob(req.b64 || '');
        bytes = new Uint8Array(bin.length);
        for (var j = 0; j < bin.length; j++) bytes[j] = bin.charCodeAt(j);
      } else {
        bytes = new Uint8Array(req.bytes);
      }
      var header = req.header || '';
      var ctMatch = header.match(/Content-Type:\\s*([^\\r\\n]+)/i);
      var ct = ctMatch ? ctMatch[1].split(';')[0].trim().toLowerCase() : '';
      // 与 packetCharset.looksBinary 同口径（2026-11-25）：强类型二进制 / 明确文本 / 其余看字节。
      // 显式编码（本包本侧或全局）覆盖判定：具体编码 → 按文本解；'二进制' → 强制字节直显。
      var encChoice = String(req.encoding || '');
      var forceBin = /^(binary|bin|octet-stream)$/i.test(encChoice) || encChoice === '\\u4e8c\\u8fdb\\u5236';
      var explicitText = !!encChoice && !/^auto$/i.test(encChoice) && !forceBin;
      var isTextCt = /^(text\\/|application\\/(json|xml|javascript|ecmascript|x-javascript|x-www-form-urlencoded|soap\\+xml|sql|x-ndjson|graphql|ld\\+json|rss\\+xml|atom\\+xml|x-httpd-php|x-sh|yaml|x-yaml))/i.test(ct);
      var binary = forceBin;
      if (!explicitText && !binary) {
        if (/^(image|audio|video|font)\\//.test(ct)) binary = true;
        else if (/^(application\\/(pdf|wasm|x-shockwave-flash|x-msdownload|x-msdos-program|x-executable|x-sharedlib|x-object|x-elf|x-7z-compressed|x-rar-compressed|x-bzip2|x-xz|x-tar|gzip|x-gzip))/i.test(ct)) binary = true;
        else if (isTextCt) binary = false;
        else if (bytes.length >= 4) {
          if (bytes[0] === 0x50 && bytes[1] === 0x4b && (bytes[2] === 0x03 || bytes[2] === 0x05 || bytes[2] === 0x07)) binary = true;
          else if (bytes[0] === 0x1f && bytes[1] === 0x8b) binary = true;
          else if (bytes[0] === 0x42 && bytes[1] === 0x5a && bytes[2] === 0x68) binary = true;
          else if (bytes[0] === 0xfd && bytes[1] === 0x37 && bytes[2] === 0x7a && bytes[3] === 0x58) binary = true;
          else if (bytes[0] === 0x37 && bytes[1] === 0x7a && bytes[2] === 0xbc && bytes[3] === 0xaf) binary = true;
          else if (bytes[0] === 0x52 && bytes[1] === 0x61 && bytes[2] === 0x72 && bytes[3] === 0x21) binary = true;
          else if (bytes[0] === 0x25 && bytes[1] === 0x50 && bytes[2] === 0x44 && bytes[3] === 0x46) binary = true;
        }
      }
      if (!explicitText && !binary) {
        var n = Math.min(bytes.length, 4096), ctrl = 0;
        for (var k = 0; k < n; k++) {
          var b = bytes[k];
          if (b === 0) { binary = true; break; }
          if (b < 9 || (b > 13 && b < 32)) ctrl++;
        }
        if (!binary && n > 0) binary = ctrl / n > 0.1;
      }
      var text = '';
      var usedLabel = '';
      if (binary) text = latin1(bytes);
      else {
        var label = explicitText ? encChoice : 'utf-8';
        usedLabel = label.toUpperCase();
        try { text = new TextDecoder(label, { fatal: false }).decode(bytes); }
        catch (err) { text = latin1(bytes); usedLabel = 'AUTO'; }
      }
      var buf = bytes.buffer;
      self.postMessage({ id: req.id, ok: true, text: text, binary: binary, charset: binary ? '' : usedLabel, totalBytes: bytes.length, bytes: buf }, [buf]);
    } else if (req.kind === 'textToBytes') {
      var s = String(req.text || ''), out = new Uint8Array(s.length);
      for (var q = 0; q < s.length; q++) out[q] = s.charCodeAt(q) & 0xFF;
      var b2 = out.buffer;
      self.postMessage({ id: req.id, ok: true, text: '', binary: false, charset: '', totalBytes: out.length, bytes: b2 }, [b2]);
    } else {
      self.postMessage({ id: req.id, ok: false, error: 'operation not supported in inline worker' });
    }
  } catch (err) {
    self.postMessage({ id: req.id, ok: false, error: String(err && err.message || err) });
  }
};`
    const url = URL.createObjectURL(new Blob([src], { type: 'application/javascript' }))
    const w = new Worker(url)
    setTimeout(() => { try { URL.revokeObjectURL(url) } catch { /* ignore */ } }, 2000)
    inlineWorker = true
    return w
  } catch {
    return null
  }
}

function ensureWorker(): Worker | null {
  if (workerBroken) return null
  if (worker) return worker
  try {
    worker = new PacketCodecWorker()
    worker.onmessage = (e: MessageEvent<any>) => {
      const msg = e.data || {}
      const p = pending.get(msg.id)
      if (!p) return
      pending.delete(msg.id)
      clearTimeout(p.timer)
      if (!msg.ok) { p.reject(new Error(msg.error || 'packet decode failed')); return }
      if (typeof msg.html === 'string') {
        p.resolve({ html: msg.html })
        return
      }
      const bytes = msg.bytes instanceof ArrayBuffer ? new Uint8Array(msg.bytes) : new Uint8Array(0)
      p.resolve({
        text: String(msg.text || ''),
        binary: !!msg.binary,
        charset: String(msg.charset || ''),
        totalBytes: Number(msg.totalBytes || bytes.length || 0),
        bytes,
      })
    }
    worker.onerror = (e) => {
      workerBroken = true
      const err = new Error('packet decode worker error: ' + (e.message || 'unknown'))
      for (const [, p] of pending) { clearTimeout(p.timer); p.reject(err) }
      pending.clear()
      try { worker?.terminate() } catch { /* ignore */ }
      worker = null
    }
  } catch {
    worker = createInlineWorker()
    if (!worker) workerBroken = true
  }
  return worker
}

function sendWorker<T>(
  w: Worker,
  payload: Record<string, any>,
  transfer: Transferable[] = [],
  fallback: () => Promise<T>,
): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const id = ++seq
    const timer = setTimeout(() => {
      pending.delete(id)
      reject(new Error('packet decode timeout'))
    }, 120_000)
    pending.set(id, { resolve, reject, timer })
    try {
      w.postMessage({ id, ...payload }, transfer)
    } catch (e: any) {
      pending.delete(id)
      clearTimeout(timer)
      // postMessage 失败（如 buffer 已被分离）→ 主线程完整兜底
      fallback().then(resolve, reject)
    }
  })
}

/**
 * 后台解码一条 base64 报文（完整文本，不截断）。
 * @param encoding 设置>页面编码：'Auto' 或具体编码名
 * @param charset  本包本侧显式编码（编码胶囊上选的）：**优先级高于 encoding**；
 *                 传 `'二进制'` 强制字节直显，传具体编码时覆盖二进制判定（2026-11-25）
 * @param host     报文所属域名（可选）：用于学习/复用全局域名编码表
 *                 （本包无 charset 声明时，按同域名其它报文声明过的编码解码）
 * @param side     'request' | 'response'（仅用于区分日志语义，不影响优先级）
 */
export function decodePacketInWorker(
  b64: string,
  opts: { encoding?: string; charset?: string; header?: string; host?: string; side?: 'request' | 'response' } = {},
): Promise<WorkerDecodeResult> {
  // 主线程先解析/登记本包声明，并决定是否用域名表兜底：
  // Worker 跑在独立线程，读不到这里的 Map，所以必须在主线程把 encoding 定好再发过去。
  //
  // 显式选择的优先级（2026-11-25）：本包本侧 > 设置>页面编码。
  // '二进制' 是"强制字节直显"的指令，必须原样透传给 Worker（不能当成字符集名）。
  const local = String(opts.charset || '').trim()
  const encoding = isBinaryCharset(local)
    ? local
    : (charsetForTextDecode(local)
      || (opts.host ? resolveDisplayEncoding(opts.host, b64, opts.encoding, opts.side) : (opts.encoding || 'Auto')))
  const w = ensureWorker()
  if (!w) return fallbackDecode(b64, { ...opts, encoding, rawLatin1: isRawLatin1Charset(local) })
  return sendWorker<WorkerDecodeResult>(
    w,
    { kind: 'decode', b64, encoding, header: opts.header, rawLatin1: isRawLatin1Charset(local) },
    [],
    () => fallbackDecode(b64, { ...opts, encoding, rawLatin1: isRawLatin1Charset(local) }),
  )
}

/** 后台解码一段原始字节（完整文本，不截断）；bytes 通过 transferable 零拷贝 */
export function decodeBytesInWorker(
  bytes: Uint8Array,
  opts: { encoding?: string; charset?: string; header?: string; host?: string } = {},
): Promise<WorkerDecodeResult> {
  // 与 base64 路径共用域名表：header 里有 charset 就用它，否则无声明时按域名编码兜底。
  // 显式选择（本包本侧 > 全局）优先，口径同 decodePacketInWorker（2026-11-25）。
  const local = String(opts.charset || '').trim()
  const encoding = isBinaryCharset(local)
    ? local
    : (charsetForTextDecode(local)
      || (opts.host ? resolveDisplayEncoding(opts.host, opts.header || '', opts.encoding) : (opts.encoding || 'Auto')))
  const w = ensureWorker()
  if (!w) return fallbackDecodeBytes(bytes, { ...opts, encoding, rawLatin1: isRawLatin1Charset(local) })
  // 复制一份再转移：调用方可能仍持有原 Uint8Array（不能让它变成 detached buffer）
  const copy = bytes.slice()
  return sendWorker<WorkerDecodeResult>(
    w,
    { kind: 'decodeBytes', bytes: copy.buffer, encoding, header: opts.header, rawLatin1: isRawLatin1Charset(local) },
    [copy.buffer],
    () => fallbackDecodeBytes(bytes, { ...opts, encoding, rawLatin1: isRawLatin1Charset(local) }),
  )
}

export interface RenderOptions {
  side: 'request' | 'response'
  requestB64?: string
  responseB64?: string
  encoding?: string
  /** 请求/响应各自的实际编码（已含域名表兜底；不传则用 encoding） */
  requestEncoding?: string
  responseEncoding?: string
  /** 报文所属域名（仅兜底路径用） */
  host?: string
  isHttps?: boolean
  /** 空响应体时 iframe 里显示的占位文案（语言文案由调用方传入；不传维持空页） */
  emptyBodyHint?: string
  /** 图片字节无法还原时 iframe 里显示的提示（语言文案由调用方传入；Worker 线程里没有翻译器） */
  imageLossyHint?: string
}

/**
 * 大段 rawText（HexEditor 的 base64/hex/latin1）→ 字节，在 Worker 里解析。
 * Worker 不可用时返回 null，由调用方同步兜底。
 */
export function textToBytesInWorker(text: string): Promise<Uint8Array | null> {
  const w = ensureWorker()
  // inline worker 只做解码兜底，不解析 base64/hex；交给 HexEditor 同步兜底
  if (!w || inlineWorker) return Promise.resolve(null)
  return sendWorker<WorkerDecodeResult>(
    w,
    { kind: 'textToBytes', text },
    [],
    () => Promise.reject(new Error('worker unavailable')),
  ).then((r) => r.bytes).catch(() => null)
}

/**
 * 后台构建「渲染」预览 HTML（解码 + HTML 拼接都在 Worker）。
 * 20MB 报文开启渲染时，主线程只接收最终 srcdoc，不参与解码/字符串构建。
 */
export function renderReplayHtmlInWorker(opts: RenderOptions): Promise<WorkerRenderResult> {
  const w = ensureWorker()
  if (!w || inlineWorker) return fallbackRender(opts)
  return sendWorker<WorkerRenderResult>(
    w,
    {
      kind: 'render',
      side: opts.side,
      requestB64: opts.requestB64 || '',
      responseB64: opts.responseB64 || '',
      encoding: opts.encoding || 'Auto',
      requestEncoding: opts.requestEncoding || '',
      responseEncoding: opts.responseEncoding || '',
      isHttps: !!opts.isHttps,
      emptyBodyHint: opts.emptyBodyHint || '',
      imageLossyHint: opts.imageLossyHint || '',
    },
    [],
    () => fallbackRender(opts),
  )
}

export interface RenderTextOptions {
  side: 'request' | 'response'
  rawRequest: string
  rawResponse: string
  isHttps?: boolean
  /** 空响应体时 iframe 里显示的占位文案（语言文案由调用方传入；不传维持空页） */
  emptyBodyHint?: string
  /**
   * 某一侧的原文是 base64 时，把**原始报文**放在这里（非空即生效，对应的 raw* 可留空）：
   * Worker 在渲染请求里顺带解码，并保留原始字节给图片分支（2026-12-06）。
   */
  requestB64?: string
  responseB64?: string
  /** 分侧编码（与 RenderOptions 同义；空 = Auto） */
  requestEncoding?: string
  responseEncoding?: string
  /** 图片字节无法还原时 iframe 里显示的提示（语言文案由调用方传入；Worker 线程里没有翻译器） */
  imageLossyHint?: string
}

/** 已有解码文本时，直接在 Worker 构建渲染 HTML（避免主线程 20MB 字符串拼接）。
 *  某一侧带 requestB64 / responseB64 时，该侧在 Worker 里顺带解码（对应的 raw* 可留空），
 *  原始字节同时留给图片分支（2026-12-06）。 */
export function renderReplayHtmlFromTextInWorker(opts: RenderTextOptions): Promise<WorkerRenderResult> {
  const w = ensureWorker()
  if (!w || inlineWorker) return fallbackRenderText(opts)
  return sendWorker<WorkerRenderResult>(
    w,
    {
      kind: 'renderText',
      side: opts.side,
      rawRequest: opts.rawRequest || '',
      rawResponse: opts.rawResponse || '',
      isHttps: !!opts.isHttps,
      emptyBodyHint: opts.emptyBodyHint || '',
      requestB64: opts.requestB64 || '',
      responseB64: opts.responseB64 || '',
      requestEncoding: opts.requestEncoding || '',
      responseEncoding: opts.responseEncoding || '',
      imageLossyHint: opts.imageLossyHint || '',
    },
    [],
    () => fallbackRenderText(opts),
  )
}

async function fallbackRender(opts: RenderOptions): Promise<WorkerRenderResult> {
  const decodeOne = async (b64: string | undefined, encoding?: string): Promise<string> => {
    if (!b64) return ''
    const api: any = typeof window !== 'undefined' ? (window as any).api : null
    if (api?.decodePacketBase64) {
      try {
        const r: any = await api.decodePacketBase64(b64, encoding || opts.encoding || 'Auto', '')
        if (r?.ok) return String(r.text || '')
      } catch { /* 继续本地兜底 */ }
    }
    return (await decodePacketToText(b64, { host: opts.host || '' })).text
  }
  const req = await decodeOne(opts.requestB64, opts.requestEncoding)
  const imageOpts: RenderImageOptions = { lossyHint: opts.imageLossyHint }
  if (opts.side === 'request') {
    return { html: buildReplayRenderHtml(req, req, !!opts.isHttps, opts.emptyBodyHint,
      { ...imageOpts, bodyBase64: () => packetBodyBase64(opts.requestB64 || '') }) }
  }
  return { html: buildReplayRenderHtml(await decodeOne(opts.responseB64, opts.responseEncoding), req, !!opts.isHttps, opts.emptyBodyHint,
    { ...imageOpts, bodyBase64: () => packetBodyBase64(opts.responseB64 || '') }) }
}

/** Worker 不可用时 renderText 的兜底：带 base64 的一侧先在主线程解码，再同步构建渲染 HTML */
async function fallbackRenderText(opts: RenderTextOptions): Promise<WorkerRenderResult> {
  const decodeOne = async (b64: string, text: string, encoding?: string): Promise<string> => {
    if (!b64) return text
    const r = await fallbackDecode(b64, { encoding: encoding || 'Auto' })
    return r.text
  }
  const reqB64 = opts.requestB64 || ''
  const resB64 = opts.responseB64 || ''
  const reqText = await decodeOne(reqB64, opts.rawRequest || '', opts.requestEncoding)
  const resText = await decodeOne(resB64, opts.rawResponse || '', opts.responseEncoding)
  const imageOpts: RenderImageOptions = { lossyHint: opts.imageLossyHint }
  if (opts.side === 'request') {
    return { html: buildReplayRenderHtml(reqText, reqText, !!opts.isHttps, opts.emptyBodyHint,
      { ...imageOpts, bodyBase64: () => packetBodyBase64(reqB64) }) }
  }
  return { html: buildReplayRenderHtml(resText, reqText, !!opts.isHttps, opts.emptyBodyHint,
    { ...imageOpts, bodyBase64: () => packetBodyBase64(resB64) }) }
}

// ============================================================================
// base64/明文自动路由渲染入口（2026-11-08）
//
// 根因回顾：重放内存里 pkt.requestText/responseText 的口径不统一——
// Go TCP 回包存 base64，本地直发/远程节点/Hex 编辑过的包存**明文**。旧「渲染」入口
// 一律按 base64 传 Worker，明文报文在 atob 处抛 InvalidCharacterError → 上层
// catch{} 静默置空 → iframe 空白（JSON API 重放多为后两条路，故"JSON 经常空白"）。
// 判别纯函数在 utils/renderRoute.ts（独立成文件供单测直接 import）。
// ============================================================================
import { routeRenderSides } from './renderRoute.ts'
export { routeRenderSides }

export interface RenderAutoOptions {
  side: 'request' | 'response'
  /** 请求报文：base64 或明文（自动判别） */
  requestText?: string
  /** 响应报文：base64 或明文（自动判别） */
  responseText?: string
  encoding?: string
  /**
   * 报文所属域名（可选）：无 charset 声明的一侧用全局域名编码表兜底。
   * 2026-11-11：渲染与编辑器共用同一张域名编码表。
   */
  host?: string
  isHttps?: boolean
  /** 空响应体时 iframe 里显示的占位文案（语言文案由调用方传入；不传维持空页） */
  emptyBodyHint?: string
  /** 图片字节无法还原时 iframe 里显示的提示（语言文案由调用方传入；Worker 线程里没有翻译器） */
  imageLossyHint?: string
}

/**
 * 渲染预览统一入口：按 `isBase64Text`（唯一判定口径）自动选路径。
 * 两侧都是 base64 → 原生 base64 路径（解码+渲染全在 Worker）；
 * 含明文侧 → 统一走 renderText 路径：base64 侧把**原始报文**交给 Worker 顺带解码
 * （2026-12-06 起不再在主线程先解一次再传文本：省一次往返与大字符串拷贝），明文侧原样传文本。
 */
export async function renderReplayAutoInWorker(opts: RenderAutoOptions): Promise<WorkerRenderResult> {
  const reqRaw = opts.requestText || ''
  const resRaw = opts.responseText || ''
  // 两侧分别定编码：本包有声明 → Auto（Worker 按头/meta 解）；无声明 → 域名表兜底。
  const requestEncoding = resolveDisplayEncoding(opts.host || '', reqRaw, opts.encoding, 'request')
  const responseEncoding = resolveDisplayEncoding(opts.host || '', resRaw, opts.encoding, 'response')
  // 两侧各判一次是不是 base64（routeRenderSides 内部也是用它判的，口径唯一）
  const reqIsB64 = !!reqRaw && isBase64Text(reqRaw)
  const resIsB64 = !!resRaw && isBase64Text(resRaw)
  if (routeRenderSides(reqRaw, resRaw) === 'b64') {
    return await renderReplayHtmlInWorker({
      side: opts.side,
      requestB64: reqRaw,
      responseB64: resRaw,
      encoding: opts.encoding,
      requestEncoding,
      responseEncoding,
      host: opts.host,
      isHttps: opts.isHttps,
      emptyBodyHint: opts.emptyBodyHint,
      imageLossyHint: opts.imageLossyHint,
    })
  }
  return await renderReplayHtmlFromTextInWorker({
    side: opts.side,
    rawRequest: reqIsB64 ? '' : reqRaw,
    rawResponse: resIsB64 ? '' : resRaw,
    // base64 侧带原始报文：Worker 在渲染请求里解码，原始字节同时留给图片分支
    requestB64: reqIsB64 ? reqRaw : '',
    responseB64: resIsB64 ? resRaw : '',
    requestEncoding,
    responseEncoding,
    isHttps: opts.isHttps,
    emptyBodyHint: opts.emptyBodyHint,
    imageLossyHint: opts.imageLossyHint,
  })
}

/** Worker 不可用时的兜底：优先让 Electron 主进程解码（不阻塞渲染线程），再退回本地完整解码 */
async function fallbackDecode(b64: string, opts: { encoding?: string; header?: string; rawLatin1?: boolean }): Promise<WorkerDecodeResult> {
  const api: any = typeof window !== 'undefined' ? (window as any).api : null
  if (api?.decodePacketBase64) {
    try {
      const r: any = await api.decodePacketBase64(b64, opts.encoding || 'Auto', opts.header || '')
      if (r?.ok) {
        return {
          text: String(r.text || ''),
          binary: !!r.binary,
          charset: String(r.charset || ''),
          totalBytes: Number(r.totalBytes || 0),
          bytes: new Uint8Array(0),
        }
      }
    } catch { /* 继续本地兜底 */ }
  }
  const bytes = await base64ToBytesChunked(b64)
  return await fallbackDecodeBytes(bytes, opts)
}

async function fallbackDecodeBytes(
  bytes: Uint8Array,
  opts: { encoding?: string; header?: string; rawLatin1?: boolean },
): Promise<WorkerDecodeResult> {
  // 显式 Latin1 族：1 字节 = 1 字符无损直显（与 Worker / 主进程 iconv 'binary' 同口径，2026-12-27）
  if (opts.rawLatin1) {
    return { text: bytesToLatin1Text(bytes), binary: true, charset: 'LATIN1', totalBytes: bytes.length, bytes }
  }
  if (typeof window !== 'undefined' && (window as any).api?.decode) {
    try {
      const text = await AutoToDecode({
        rawBytes: bytes,
        encoding: opts.encoding || 'Auto',
        header: opts.header || '',
      })
      if (typeof text === 'string') {
        return { text, binary: false, charset: '', totalBytes: bytes.length, bytes }
      }
    } catch { /* 继续本地兜底 */ }
  }
  try {
    const label = /^auto$/i.test(opts.encoding || '') ? 'utf-8' : (opts.encoding || 'utf-8')
    return {
      text: new TextDecoder(label, { fatal: false }).decode(bytes),
      binary: false, charset: '', totalBytes: bytes.length, bytes,
    }
  } catch { /* latin1 */ }
  const CHUNK = 8192
  const parts: string[] = []
  for (let i = 0; i < bytes.length; i += CHUNK) {
    parts.push(String.fromCharCode.apply(null, bytes.subarray(i, Math.min(i + CHUNK, bytes.length)) as unknown as number[]))
  }
  return { text: parts.join(''), binary: false, charset: '', totalBytes: bytes.length, bytes }
}

/** 字节 → latin1 文本（分块拼接，任意字节无损） */
function bytesToLatin1Text(bytes: Uint8Array): string {
  const parts: string[] = []
  for (let i = 0; i < bytes.length; i += 8192) {
    parts.push(String.fromCharCode.apply(null, bytes.subarray(i, Math.min(i + 8192, bytes.length)) as unknown as number[]))
  }
  return parts.join('')
}

/** 最后一级兜底：base64 → 字节分块转换，每 1MB 让出事件循环，避免渲染线程假死 */
async function base64ToBytesChunked(b64: string): Promise<Uint8Array> {
  let binary = ''
  try { binary = atob(b64) } catch { return new Uint8Array(0) }
  const bytes = new Uint8Array(binary.length)
  const CHUNK = 1 << 20
  for (let i = 0; i < binary.length; i += CHUNK) {
    const end = Math.min(i + CHUNK, binary.length)
    for (let j = i; j < end; j++) bytes[j] = binary.charCodeAt(j)
    if (end < binary.length) await new Promise((r) => setTimeout(r, 0))
  }
  return bytes
}

/** 应用退出/热更新时释放 worker */
export function disposePacketCodecWorker(): void {
  for (const [, p] of pending) { clearTimeout(p.timer); p.reject(new Error('worker disposed')) }
  pending.clear()
  try { worker?.terminate() } catch { /* ignore */ }
  worker = null
}
