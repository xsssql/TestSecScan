/*文件名:packetCharset.ts
 * 报文编码统一链(2026-09-29,全 GUI 高亮报文编辑框共用)
 *
 * 所有报文高亮显示组件(扫描URL/数据包重放/扫描结果/全局Hook/拦截数据包等)统一走这里:
 *   装载:decodePacketToText —— 智能解码显示
 *     优先级(2026-11-25 起五档,见 resolvePacketCharset):
 *       ① 本包本侧显式编码(编码胶囊上手动选的,只作用于这一条报文)
 *       ② 用户显式设置(设置>页面编码)
 *       ③ 本包协议头 charset
 *       ④ 本包 HTML meta charset
 *       ⑤ 域名缓存(会话级 Map,防无声明页面,主进程探测结果也回填这里)
 *   发送:encodePacketFromText —— 按装载时的同一编码编码回字节(字节闭环)
 *   二进制包(图片/压缩流等):自动 latin1 字节透明模式,编辑(含尾部追加文本)逐字节还原
 *   显式编码优先于二进制判定:①/② 选了 UTF-8/GB2312 等具体编码时,即使判定为二进制
 *   也按该编码解码(否则"选了编码仍乱码"——二进制分支从不吃编码,2026-11-25 用户报障)
 *
 * 域名缓存只存"确定性"编码;chardet 对纯 ASCII 内容默认猜的 ISO-8859-1/Latin1 属
 * "无信息"猜测——不缓存、不硬解,返回 Auto 交给主进程 smartDecode 按可读性评分。
 */
import { AutoToDecode, AutoToEncode, DetectEncoding } from '@/components/js/tools'
import { pageEncoding } from '@/components/js/utils/pageEncoding'
// 2026-12-06：渲染视图的图片分支要从「当前显示的这一份」报文字节里切正文（见 packetBodyBase64）。
// htmlProcessor 是零依赖模块（单测直接 import、也跑在 Worker 里），反向依赖它不成环。
import { bodyOffsetOfBytes, bytesToBase64Chunked } from '../htmlProcessor.ts'

// 域名 → 页面编码（会话级、跨组件共享；不落盘）。
// 2026-11-11 用户口径：任一报文（请求或响应）里出现 charset 声明（协议头 / HTML meta）就记到该域名，
// 报文自身没有声明时用它兜底；重启后由「扫描URL 列表遍历 / 各高亮框装载报文」重新学习。
const hostCharsetCache = new Map<string, DomainCharsetEntry>()

// 是否运行在真实 Electron 环境(浏览器调试模式无 window.api,主进程编解码不可用)
export function hasNativeCodec(): boolean {
  return typeof window !== 'undefined' && !!(window as any).api
}

// 编码名规范化:UTF-8 统一大写,其余原样(徽章显示与发送分支判断统一)
export function normalizeCharset(cs: string): string {
  const c = (cs || '').trim()
  if (!c) return ''
  if (/^utf-?8$/i.test(c)) return 'UTF-8'
  return c
}

// ==================== 域名级编码登记（全局共享）====================
//
// 优先级只用于"同一域名出现多种声明时谁生效"：
//   3 = 响应协议头（HTTP 语义上最权威）
//   2 = HTML meta
//   1 = 主进程/chardet 探测、请求协议头
// 同优先级保留**先记录**的值，避免同一站点不同接口的 charset 来回覆盖。
// 域名表只存"确定性"信息：Auto / latin1 / ISO-8859-1 这类无信息猜测不记。
interface DomainCharsetEntry { charset: string; priority: number }

const NO_INFO_CHARSET_RE = /^(auto|latin1|latin-1|iso-?8859-1|windows-1252|ascii|us-ascii)$/i

/** 编码胶囊上"不是字符集解码"的两个特殊取值（与 main 进程 ENCODING_CONFIG 的 Special 组同名） */
export const CHARSET_AUTO = 'Auto'
export const CHARSET_BINARY = '二进制'

/**
 * 本包本侧显式编码是否"有效选择"（Auto / 空 不算）。
 * 注意 `CHARSET_BINARY`（中文标签）也算有效选择 —— 它表示"强制按字节直显"。
 */
export function isExplicitCharset(charset: string): boolean {
  const c = String(charset || '').trim()
  if (!c) return false
  if (/^auto$/i.test(c)) return false
  return true
}

/** 显式选择是否表示"强制二进制（latin1 字节直显）" */
export function isBinaryCharset(charset: string): boolean {
  const c = String(charset || '').trim()
  return /^(binary|bin|octet-stream)$/i.test(c) || c === CHARSET_BINARY
}

/**
 * 本包本侧显式选择了"二进制"（用于二进制判定短路）。
 * 只认本包本侧：全局设置里的"二进制"是全局默认值，仍可被本包本侧的具体编码覆盖。
 */
export function isLocalBinaryChoice(charset?: string): boolean {
    return isBinaryCharset(String(charset || '').trim())
}

/**
 * 显式选择是否是「单字节直读」编码（Latin1 / ISO-8859-1 / ISO-8859-1(Raw) / ASCII）。
 * 2026-12-27：这类编码在报文框里按 **1 字节 = 1 字符** 无损直显（与「二进制」同一口径），
 * 不再映射成 Windows-1252（`€` 之类的字符回写时会把 0x80-0x9F 的字节改坏）。
 * 只对**本包本侧显式选择**生效；协议头声明的 ISO-8859-1 仍按 Web 惯例走 Windows-1252。
 * Worker 侧的镜像判断见 packetCodec.worker.ts 的 isRawLatin1Choice。
 */
export function isRawLatin1Charset(charset?: string): boolean {
    const c = String(charset || '').trim()
    return /^(latin-?1|iso-8859-1(\(raw\))?|ascii|us-ascii)$/i.test(c)
}

/**
 * 域名归一化：从 `https://a.com:8080/path` / `a.com:8080` / `[::1]:80` 里取纯域名。
 * 统一小写、去端口/路径/协议/userinfo（用户口径是"域名"，同域不同端口共享编码）。
 */
export function normalizeHostKey(input: string): string {
  let s = String(input || '').trim()
  if (!s) return ''
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(s)) {
    try {
      const hn = new URL(s).hostname.toLowerCase()
      return hn.startsWith('[') && hn.endsWith(']') ? hn.slice(1, -1) : hn
    } catch { /* 非法 URL：继续按裸 host 处理 */ }
  }
  s = s.replace(/^[^@/]*@/, '')        // userinfo
  s = s.split(/[/?#]/)[0]               // path / query / fragment
  if (s.startsWith('[')) {              // IPv6: [::1]:8080
    const end = s.indexOf(']')
    return (end > 0 ? s.slice(1, end) : s).toLowerCase()
  }
  return s.split(':')[0].toLowerCase()  // host:port
}

/**
 * 记录域名编码。`priority` 见上方说明；只有更高优先级才会覆盖，同级保留先记录值。
 */
export function rememberDomainCharset(hostOrUrl: string, charset: string, priority = 1): void {
  const host = normalizeHostKey(hostOrUrl)
  const cs = normalizeCharset(charset)
  if (!host || !cs || NO_INFO_CHARSET_RE.test(cs)) return
  const cur = hostCharsetCache.get(host)
  if (!cur || priority > cur.priority) hostCharsetCache.set(host, { charset: cs, priority })
}

/** 取域名编码（无记录返回空串）。 */
export function getDomainCharset(hostOrUrl: string): string {
  return hostCharsetCache.get(normalizeHostKey(hostOrUrl))?.charset || ''
}

/** 清空域名编码表（测试用；正常运行不清，跨任务共享）。 */
export function clearDomainCharsets(): void {
  hostCharsetCache.clear()
}

/** 宽松 base64 判定（用于区分"头字段是 base64"还是"本来就是明文"）。 */
const B64_ONLY_RE = /^[A-Za-z0-9+/\r\n]+={0,2}$/
function looksLikeB64Text(s: string): boolean {
  if (!s || s.length < 8) return false
  const compact = s.replace(/[\r\n]/g, '')
  return compact.length % 4 === 0 && B64_ONLY_RE.test(compact)
}

/** 协议头字段（base64 或明文）→ 头文本（最多 maxBytes 字节）。 */
function headerTextOfMaybeB64(raw: string, maxBytes = 8192): string {
  if (!raw) return ''
  if (looksLikeB64Text(raw)) {
    const bytes = b64ToBytesPrefix(raw, maxBytes)
    return bytes ? splitHeaderText(bytesToText(bytes)) : ''
  }
  return splitHeaderText(raw)
}

/** 从完整报文（base64 或明文）的正文开头找 HTML `<meta charset>`。 */
function metaCharsetOfMaybeB64(raw: string): string {
  if (!raw) return ''
  let head = ''
  if (looksLikeB64Text(raw)) {
    const bytes = b64ToBytesPrefix(raw, 65536)
    if (!bytes || bytes.length === 0) return ''
    const headerEnd = findHeaderEndBytes(bytes)
    const bodyStart = headerEnd >= 0 ? headerEnd : 0
    head = bytesToText(bytes.subarray(bodyStart, Math.min(bytes.length, bodyStart + 40960)))
  } else {
    head = raw.slice(0, 65536)
    const crlf = head.indexOf('\r\n\r\n')
    const lf = head.indexOf('\n\n')
    const start = crlf >= 0 ? crlf + 4 : (lf >= 0 ? lf + 2 : 0)
    head = head.slice(start, start + 40960)
  }
  return head.match(/<meta[^>]*charset=["']?([\w-]+)/i)?.[1] || ''
}

export interface CharsetLearnSource {
  /** 域名 / Domain 字段 / 完整 URL（内部归一化） */
  host?: string
  /** 单独的协议头字段（base64 或明文；如 RequestHeadersRaw / ResponseHeadersRaw） */
  headerText?: string
  /** 完整报文（base64 或明文；如 RawRequestOriginal / RawResponseOriginal） */
  raw?: string
  /** 协议头声明的优先级（响应头传 3，请求头传 1；默认 2） */
  headerPriority?: number
}

/**
 * 从一条报文/一个头字段里学习域名编码（写全局域名表），返回本包**自身声明**的编码（没有则空串）。
 *
 * 用途（2026-11-11）：浏览器的页面编码设置选 Auto 时，部分站点响应头/HTML 都不写 charset，
 * 只靠"本包探测"会乱码；只要同一域名下**任何**一个请求或响应声明过编码，就应作为该域名的
 * 兜底编码供所有高亮框（编辑器 / 渲染 / Worker）使用。
 */
export function learnCharsetFromPacket(src: CharsetLearnSource): string {
  const host = normalizeHostKey(src.host || '')
  if (!host) return ''
  const priority = src.headerPriority ?? 2

  let found = ''
  if (src.headerText) {
    // 头字段可能是明文，也可能是 base64（RequestHeadersRaw 是 []byte 的 JSON 序列化）；
    // headerTextOfMaybeB64 两种都兼容，且能顺带剥掉正文只留头。
    const ht = headerTextOfMaybeB64(src.headerText)
    const cs = normalizeCharset(headerCharsetOf(ht))
    if (cs) { rememberDomainCharset(host, cs, priority); found = cs }
  }
  if (!found && src.raw) {
    const cs = normalizeCharset(headerCharsetOf(headerTextOfMaybeB64(src.raw)))
    if (cs) { rememberDomainCharset(host, cs, priority); found = cs }
  }
  // 协议头没有声明时再看 HTML meta（很多站点只在页面里写 meta）
  if (!found && src.raw) {
    const meta = normalizeCharset(metaCharsetOfMaybeB64(src.raw))
    if (meta) { rememberDomainCharset(host, meta, 2); found = meta }
  }
  return found ? normalizeCharset(found) : ''
}

/**
 * 决定"用户显式选了哪个编码"（2026-11-25 起两级）：
 *   ① 本包本侧显式编码（编码胶囊上手动选的，只作用于这一条报文的这一侧）—— 最高优先级；
 *   ② 设置>页面编码（全局）。
 * 都没有（或都是 Auto）返回空串，表示"交给自动链"（协议头 / meta / 域名表 / 探测）。
 *
 * ⚠ 为什么不干脆让全局设置永远盖过本包：用户口径是"扫描URL 里这一条的响应是 GBK，
 *   别的接口是 UTF-8"这类**单包纠偏**；全局是兜底默认值，单包选择了就应当以单包为准。
 */
export function resolveExplicitCharset(local?: string, global?: string): string {
  const lv = charsetForTextDecode(local ?? '')
  if (lv) return lv
  const gv = charsetForTextDecode(global ?? pageEncoding.value ?? '')
  if (gv) return gv
  return ''
}

/**
 * Worker 解码前决定"用哪个编码"（主线程侧，避免 Worker 读不到域名表）：
 *   · 本包本侧显式编码 / 用户显式页面编码 → 直接用；
 *   · 本包有 charset 声明 → 用声明值（同时已登记域名表）；
 *   · 本包无声明但域名表有 → 用域名编码；
 *   · 都没有 → Auto（交给 Worker 的 chardet）。
 *
 * @param explicit 调用方传入的显式编码（通常是 `resolveExplicitCharset(local, global)` 的结果）
 */
export function resolveDisplayEncoding(
    host: string,
    raw: string,
    explicit?: string,
    side?: 'request' | 'response',
): string {
  const ex = resolveExplicitCharset(explicit)
  if (ex) return ex
  const declared = learnCharsetFromPacket({ host, raw, headerPriority: side === 'request' ? 1 : 3 })
  if (declared) return declared
  return getDomainCharset(host) || 'Auto'
}

// base64 → 原始字节(失败返回 null)
export function b64ToBytes(b64: string): Uint8Array | null {
  if (!b64) return null
  try {
    const binary = atob(b64)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
    return bytes
  } catch { return null }
}

// 字节 → base64
export function bytesToB64(bytes: Uint8Array): string {
  let binary = ''
  for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i])
  return btoa(binary)
}

// 完整报文（base64，Go []byte 的 JSON 序列化口径）→ **正文段**的 base64（「渲染」视图里图片的 data URI 用，
// 见 htmlProcessor.buildImageRenderHtml）。2026-12-06：从**当前显示的这一份**报文字节里切正文 ——
// 行上的 ResponseBody 恒为「原始包」正文，用户选「修改后」时两者并不一致；也不依赖已解码文本
// （显式编码 / 域名编码表会让二进制判定失效，图片字节变成替换符后就还原不回来）。
// 不是 base64 / 没有头体分隔符 → 空串（调用方退回从已解码文本还原字节）。
export function packetBodyBase64(rawB64: string): string {
  if (!rawB64) return ''
  const bytes = b64ToBytes(rawB64)
  if (!bytes) return ''
  const off = bodyOffsetOfBytes(bytes)
  return off < 0 ? '' : bytesToBase64Chunked(bytes.subarray(off))
}

// 字节 → latin1 文本(1 字节 = 1 字符,无损直显)
// 2026-10-21：逐字符 `str +=` 在 20MB 报文上会明显卡主线程；改为按 8KB 分块
// `String.fromCharCode.apply`，同样无损但快很多。
export function bytesToText(bytes: Uint8Array): string {
  if (!bytes || bytes.length === 0) return ''
  const CHUNK = 8192
  const parts: string[] = []
  for (let i = 0; i < bytes.length; i += CHUNK) {
    const sub = bytes.subarray(i, Math.min(i + CHUNK, bytes.length))
    parts.push(String.fromCharCode.apply(null, sub as unknown as number[]))
  }
  return parts.join('')
}

// latin1 文本 → 字节(1 字符取低 8 位,无损还原)
export function textToBytes(text: string): Uint8Array {
  const arr = new Uint8Array(text.length)
  for (let i = 0; i < text.length; i++) arr[i] = text.charCodeAt(i) & 0xFF
  return arr
}

// 拆分报文头(ASCII,latin1 无损)
export function splitHeaderText(text: string): string {
  const idx = text.indexOf('\r\n\r\n') !== -1 ? text.indexOf('\r\n\r\n') : text.indexOf('\n\n')
  return idx !== -1 ? text.slice(0, idx) : text
}

/**
 * 从报文头里取正文的 Content-Type（小写，已剥掉 `; charset=...` 等参数）。
 * 只认**正文**的 Content-Type：报文头里可能同时有 `Content-Type` 与其它同名前缀字段
 * （如 `X-Content-Type-Options`），正则要求行首，不会误取。
 */
export function contentTypeOf(headerText: string): string {
  const m = (headerText || '').match(/^Content-Type:\s*([^\r\n]+)/im)
  return m ? m[1].split(';')[0].trim().toLowerCase() : ''
}

/**
 * 二进制包判定（2026-11-25 修订，用户报障：`.xlsx` 文件下载整屏乱码且页面编码无效）。
 *
 * 旧口径只看 Content-Type 关键词：`octet-stream` / `zip` 一律无条件判二进制 ⇒
 *   · 内网文件服务常把 `.xlsx/.docx/.zip` 这类（本身就是 zip 容器）回成
 *     `application/octet-stream` 或 `application/zip`，连**文本内容**的下载也被判死；
 *   · 被判二进制后 latin1 字节透明直显（中文按字节摊成 `ä¸­æ–‡`），且 `charset` 被置空，
 *     用户在「设置>页面编码」里选 UTF-8/GB2312 完全无效 —— 二进制分支根本不吃编码。
 *
 * 新口径（先看"字节到底能不能当文本读"，再看类型声明）：
 *   0. 主旨：**强类型二进制**（image/audio/video/font/pdf/wasm/可执行容器）直接判二进制；
 *   1. `text/*`、json/xml/javascript/form 等明确文本类型直接判文本；
 *   2. 其余（octet-stream / zip / 无声明 / 未知类型）交给**字节形态**决定：
 *      有 NUL 或控制字符密集 ⇒ 二进制；否则能按文本读 ⇒ 文本（编码照常走编码链）。
 *   3. 补齐压缩包魔数（PK\\x03\\x04 等）：真 zip 体的前 4 字节必然是包签名，
 *      而 NUL/控制字符密度对已压缩数据同样成立 —— 这一条只是让判定更稳、更早短路。
 */
export function looksBinary(bytes: Uint8Array, headerText: string): boolean {
  const ct = contentTypeOf(headerText)

  // ① 强类型二进制：这些类型的内容不会是可读文本，统一按字节直显
  if (/^(image|audio|video|font)\//.test(ct)) return true
  if (/^(application\/(pdf|wasm|x-shockwave-flash|vnd\.android\.package-archive|x-msdownload|x-msdos-program|x-executable|x-sharedlib|x-object|x-elf|vnd\.microsoft\.portable-executable|x-7z-compressed|x-rar-compressed|x-bzip2|x-xz|x-tar|x-gzip))/i.test(ct)) return true
  // gzip/deflate/br 传输编码的体是压缩流，同样按字节
  if (/^(application\/(gzip|x-gzip))/i.test(ct)) return true

  // ② 明确文本类型：直接文本（编码链负责后续字符集）
  if (/^(text\/|application\/(json|xml|javascript|ecmascript|x-javascript|x-www-form-urlencoded|soap\+xml|sql|x-ndjson|graphql|ld\+json|rss\+xml|atom\+xml|x-httpd-php|x-sh|yaml|x-yaml))/i.test(ct)) {
    return false
  }

  // ③ 压缩包魔数（octet-stream/zip 里混着真包与"伪装成下载的文本"）
  if (bytes.length >= 4) {
    if (bytes[0] === 0x50 && bytes[1] === 0x4b && (bytes[2] === 0x03 || bytes[2] === 0x05 || bytes[2] === 0x07)) return true // PK\x03\x04 / PK\x05\x06 / PK\x07\x08
    if (bytes[0] === 0x1f && bytes[1] === 0x8b) return true // gzip
    if (bytes[0] === 0x42 && bytes[1] === 0x5a && bytes[2] === 0x68) return true // bzip2
    if (bytes[0] === 0xfd && bytes[1] === 0x37 && bytes[2] === 0x7a && bytes[3] === 0x58) return true // xz
    if (bytes[0] === 0x37 && bytes[1] === 0x7a && bytes[2] === 0xbc && bytes[3] === 0xaf) return true // 7z
    if (bytes[0] === 0x52 && bytes[1] === 0x61 && bytes[2] === 0x72 && bytes[3] === 0x21) return true // rar
    if (bytes[0] === 0x25 && bytes[1] === 0x50 && bytes[2] === 0x44 && bytes[3] === 0x46) return true // pdf
    if (bytes[0] === 0x00 && bytes[1] === 0x61 && bytes[2] === 0x73 && bytes[3] === 0x6d) return true // wasm
  }

  // ④ 字节形态：NUL 或控制字符密集 ⇒ 二进制；否则当文本（能解就按编码链解）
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

/**
 * 判定某个"显式编码选择"能否真的用来解码文本。
 * `Auto` / `空` / `二进制` 都不是字符集 → 返回空串（调用方继续走自动链或字节直显）。
 * 供 `looksBinary` 的调用方使用：显式选了具体编码（UTF-8/GB2312…）时，
 * 即使判成二进制也必须按该编码解码 —— 用户的选择高于自动判定（2026-11-25 用户口径）。
 */
export function charsetForTextDecode(charset: string): string {
  const c = String(charset || '').trim()
  if (!c || /^auto$/i.test(c) || isBinaryCharset(c)) return ''
  return normalizeCharset(c)
}

// 从报文头提取显式声明的 charset(如 UTF-8/GBK);无声明返回 ''
export function headerCharsetOf(headerText: string): string {
  const m = headerText.match(/charset=([\w-]+)/i)
  return m ? m[1] : ''
}

/**
 * 在**字节流**里找 HTTP 头/体分隔符，返回正文起始下标；没有分隔符返回 -1。
 * 2026-10-21：旧实现先 `bytesToText(整包)` 再找 `\r\n\r\n`，20MB 包为了取一段
 * 头部信息要额外构造一份 20MB 字符串；这里直接扫字节，零大字符串分配。
 */
export function findHeaderEndBytes(bytes: Uint8Array): number {
  let lfEnd = -1
  for (let i = 0; i < bytes.length; i++) {
    if (bytes[i] !== 10) continue
    // CRLFCRLF：当前 \n 前是 \r，后面紧跟 \r\n ⇒ 正文从 i+3 开始
    if (bytes[i - 1] === 13 && bytes[i + 1] === 13 && bytes[i + 2] === 10) {
      return i + 3
    }
    // LFLF：当前 \n 后紧跟 \n ⇒ 正文从 i+2 开始
    if (lfEnd === -1 && bytes[i + 1] === 10) lfEnd = i + 2
  }
  return lfEnd
}

/** base64 → 原始字节长度（不真正解码，用于超大报文先判断大小） */
export function b64ByteLength(b64: string): number {
  if (!b64) return 0
  // 常见报文 base64 无换行：直接用长度计算，避免对 20MB 字符串做 JS 逐字符扫描
  if (b64.length > 65536 && b64.indexOf('\n') === -1 && b64.indexOf('\r') === -1) {
    const pad = b64.endsWith('==') ? 2 : (b64.endsWith('=') ? 1 : 0)
    return Math.max(0, Math.floor(b64.length * 3 / 4) - pad)
  }
  let chars = 0
  let pad = 0
  for (let i = 0; i < b64.length; i++) {
    const c = b64.charCodeAt(i)
    if (c === 10 || c === 13 || c === 32 || c === 9) continue
    if (c === 61) pad++          // '='
    chars++
  }
  return Math.max(0, Math.floor(chars * 3 / 4) - pad)
}

/** 只取 base64 前 bytes 个字节对应的前缀（用于超大报文的预览/探测，避免全量解码） */
function b64PrefixForBytes(b64: string, bytes: number): string {
  if (bytes <= 0) return ''
  const need = Math.ceil(bytes / 3) * 4
  if (need >= b64.length) return b64
  const head = b64.slice(0, need)
  if (head.indexOf('\n') === -1 && head.indexOf('\r') === -1) return head
  // 极少数带换行的 base64：按非空白字符数补齐到 4 的倍数
  let out = ''
  let taken = 0
  for (let i = 0; i < b64.length && taken < need; i++) {
    const c = b64.charCodeAt(i)
    if (c === 10 || c === 13 || c === 32 || c === 9) continue
    out += b64[i]
    taken++
  }
  return out
}

/** 解码 base64 的前 bytes 个字节（不构造完整字节数组） */
function b64ToBytesPrefix(b64: string, bytes: number): Uint8Array | null {
  if (bytes <= 0) return new Uint8Array(0)
  const prefix = b64PrefixForBytes(b64, bytes)
  return b64ToBytes(prefix)
}

// 解析报文应使用的编码(优先级:本包本侧显式 > 显式设置 > 协议头声明 > HTML meta 声明 > 域名缓存 > 主进程探测)
export async function resolvePacketCharset(
    host: string,
    headerText: string,
    rawB64: string,
    bytes?: Uint8Array,
    side?: 'request' | 'response',
    localCharset?: string,
): Promise<string> {
  const ex = resolveExplicitCharset(localCharset)
  if (ex) return ex

  // ② 本包协议头声明（响应头优先于请求头；同时登记到域名表，供同域无声明报文兜底）
  // 调用方没单独传头字段时，从完整报文里取（否则只有头里写了 charset 的站点会走到探测/兜底）。
  const headerPriority = side === 'request' ? 1 : 3
  const headText = headerText || (rawB64 ? headerTextOfMaybeB64(rawB64) : '')
  const hc = normalizeCharset(headerCharsetOf(headText))
  if (hc) { rememberDomainCharset(host, hc, headerPriority); return hc }

  // 头部/meta/探测都只需要开头几十 KB，绝不把 20MB 全量送进主进程
  let headBytes: Uint8Array | null = bytes ? bytes.subarray(0, 65536) : null
  if (!headBytes && rawB64) headBytes = b64ToBytesPrefix(rawB64, 65536)
  if (headBytes && headBytes.length > 0) {
    try {
      const head = bytesToText(headBytes.subarray(0, 40960))
      const mc = normalizeCharset(head.match(/<meta[^>]*charset=["']?([\w-]+)/i)?.[1] || '')
      // ③ 本包 HTML meta 声明（同样登记域名表）
      if (mc) { rememberDomainCharset(host, mc, 2); return mc }
    } catch { /* meta 探测失败继续 */ }
  }

  // ④ 域名表兜底：同域名其它报文声明过编码（用户报障的核心诉求）
  const cached = getDomainCharset(host)
  if (cached) return cached

  // ⑤ 主进程探测（结果也登记域名表；优先级低于显式声明）
  if (rawB64 && hasNativeCodec() && headBytes && headBytes.length > 0) {
    try {
      // 复制成独立 64KB 样本：避免 IPC 把底层大 buffer 整个序列化过去
      const sample = headBytes.length > 65536 ? headBytes.slice(0, 65536) : headBytes.slice(0)
      const detected = await DetectEncoding(headText, sample)
      if (detected && detected !== 'Auto') {
        if (/latin1|iso-8859-1/i.test(detected)) return 'Auto' // chardet 无信息猜测:不缓存、不硬解
        rememberDomainCharset(host, detected, 1)
        return detected
      }
    } catch { /* 探测失败走 Auto 兜底 */ }
  }
  return 'Auto'
}

export interface PacketDecodeResult {
  text: string           // 编辑器展示文本
  charset: string        // 实际使用的编码('' = 二进制模式或未探测到;徽章显示用)
  binary: boolean        // 是否二进制包(latin1 字节透明模式)
  totalBytes?: number    // 原始字节数（预览/徽章显示用）
  truncated?: boolean    // text 是否只是前缀（完整字节仍在 b64/Hex 里）
}

export interface PacketDecodeOptions {
  host: string
  headerText?: string
  /**
   * 本包本侧显式编码（编码胶囊上用户选的，如 'GBK' / 'UTF-8' / '二进制'）。
   * 优先级高于「设置>页面编码」，且**覆盖二进制判定**：选了具体编码就按它解，
   * 选 '二进制' 则强制 latin1 直显（2026-11-25）。
   */
  charset?: string
  /**
   * 展示文本上限（字符）。
   * ★ 常规报文展示不得使用（用户要求"完整报文不截断"）；保留给确有需要的特殊预览。
   */
  maxDisplayChars?: number
  /** 二进制展示字节上限；同样仅为特殊预览保留，常规链路不得使用 */
  maxBinaryDisplayBytes?: number
}

// 报文原文(base64)→ 解码后的展示文本:
//   二进制包 → latin1 字节透明直显(无损,可尾部追加);
//   文本包   → 按探测编码解码(主进程 Auto 支持协议头/meta);
// 解码失败或不可用时兜底 latin1 直显,保证编辑器绝不空白
//
// 2026-10-21 性能修复：
//   · 先按 base64 长度算原始字节数，探测/取头只解前 8KB，不再为取头构造 20MB 字符串；
//   · 传入 maxDisplayChars/maxBinaryDisplayBytes 时只解码前缀（编辑器/预览用），
//     完整字节仍留在原 base64 上供 Hex 查看与发送；
//   · 编码探测只把前 64KB 交给主进程（主进程本来就只分析 64KB），避免 20MB IPC。
export async function decodePacketToText(
    b64: string,
    opts: PacketDecodeOptions = { host: '' }
): Promise<PacketDecodeResult> {
  if (!b64) return { text: '', charset: '', binary: false, totalBytes: 0, truncated: false }

  const totalBytes = b64ByteLength(b64)
  // 探测只需要开头 8KB；即使 20MB 报文也不在这里全量解码
  const probeBytes = b64ToBytesPrefix(b64, 8192)
  if (!probeBytes) return { text: '', charset: '', binary: false, totalBytes, truncated: false }

  const probeHeaderEnd = findHeaderEndBytes(probeBytes)
  const probeHeaderText = probeHeaderEnd >= 0
      ? bytesToText(probeBytes.subarray(0, probeHeaderEnd - (probeBytes[probeHeaderEnd - 2] === 10 && probeBytes[probeHeaderEnd - 1] === 10 ? 2 : 4)))
      : splitHeaderText(bytesToText(probeBytes))
  const header = opts.headerText !== undefined ? opts.headerText : probeHeaderText
  // 显式编码覆盖二进制判定（2026-11-25）：
  //   选了具体编码 ⇒ 即使 looksBinary 为真也按文本解码（用户已经明确"这不是要看字节"）；
  //   选了"二进制" ⇒ 即使 looksBinary 为假也按字节直显（用户主动要求）。
  const localCS = String(opts.charset || '').trim()
  const explicitCs = resolveExplicitCharset(localCS)
  const forceBinary = isLocalBinaryChoice(localCS) || (isBinaryCharset(pageEncoding.value) && !charsetForTextDecode(localCS))
  const binary = forceBinary || (!explicitCs && looksBinary(probeBytes, header))
  const maxBinary = opts.maxBinaryDisplayBytes ?? Infinity
  const maxChars = opts.maxDisplayChars ?? Infinity

  if (binary) {
    const shownBytes = Math.min(totalBytes, Math.max(0, maxBinary))
    const raw = shownBytes >= totalBytes
        ? (b64ToBytes(b64) || new Uint8Array(0))
        : (b64ToBytesPrefix(b64, shownBytes) || new Uint8Array(0))
    // b64 前缀按 4 字符组取，可能多解出 1~2 字节；这里裁到精确上限
    const bytes = raw.length > shownBytes ? raw.subarray(0, shownBytes) : raw
    return {
      text: bytesToText(bytes),
      charset: '',
      binary: true,
      totalBytes,
      truncated: shownBytes < totalBytes,
    }
  }

  // 文本：有展示上限时只解码前缀（UTF-8 最坏 4 字节/字符，按 2 估算已覆盖绝大多数正文；
  // 截出来的文本若仍超上限，下面再 slice 一次）
  const wantBytes = maxChars === Infinity
      ? totalBytes
      : Math.min(totalBytes, Math.max(8192, Math.ceil(maxChars * 2)))
  const bytes = wantBytes >= totalBytes
      ? (b64ToBytes(b64) || new Uint8Array(0))
      : (b64ToBytesPrefix(b64, wantBytes) || new Uint8Array(0))

  const headerEnd = findHeaderEndBytes(bytes)
  let headerText = ''
  let separator = ''
  let bodyBytes = bytes
  if (headerEnd >= 0) {
    const lflf = headerEnd >= 2 && bytes[headerEnd - 2] === 10 && bytes[headerEnd - 1] === 10
    const sepLen = lflf ? 2 : 4
    headerText = bytesToText(bytes.subarray(0, headerEnd - sepLen))
    separator = lflf ? '\n\n' : '\r\n\r\n'
    bodyBytes = bytes.subarray(headerEnd)
  }

  let text = ''
  let charset = ''
  if (hasNativeCodec()) {
    try {
      const enc = await resolvePacketCharset(opts.host || '', headerText, b64, bytes, undefined, opts.charset)
      const bodyText = await AutoToDecode({ rawBytes: bodyBytes, encoding: enc, header })
      text = headerEnd >= 0 ? headerText + separator + bodyText : bodyText
      charset = enc && enc !== 'Auto' && enc !== 'auto' ? normalizeCharset(enc) : 'AUTO'
    } catch { /* 落入 latin1 兜底 */ }
  }
  if (!text) text = headerEnd >= 0 ? headerText + separator + bytesToText(bodyBytes) : bytesToText(bytes)

  let truncated = wantBytes < totalBytes
  if (maxChars !== Infinity && text.length > maxChars) {
    text = text.slice(0, maxChars)
    truncated = true
  }
  return { text, charset, binary: false, totalBytes, truncated }
}

// 报文原文(base64) → **同步**解码文本(渲染专用,2026-10-16):
//   为什么需要它:渲染 iframe 的 srcdoc 必须是同步值(Vue computed/模板直出),不能 await 主进程探测;
//   而 `decodePacketToText` 是异步的,渲染路径此前干脆绕过整条编码链 —— 直接 atob 当文本用,
//   于是 UTF-8/GBK 站点的渲染页全是乱码(2026-10-16 用户报障:「扫描URL」渲染乱码)。
//
//   优先级与 `resolvePacketCharset` **完全一致**,只少"主进程探测"这一档
//   (那一档的结果已由编辑器链路写进行上的 `detectedCharset`,作为 charsetHint 传进来):
//     用户显式设置(设置>页面编码) > 本包协议头 charset > 本包 HTML meta charset
//     > 域名表(同域其它报文声明过的编码) > charsetHint > UTF-8
//   二进制包(图片/压缩流等)与 `decodePacketToText` 同口径:latin1 字节透明直显(无损);
//   UTF-8 严格解码失败时也回落 latin1(绝不因解码失败把内容变成一串 U+FFFD)。
export function decodePacketTextSync(
    b64: string,
    opts: { charsetHint?: string; headerText?: string; host?: string; side?: 'request' | 'response'; charset?: string } = {}
): string {
  if (!b64) return ''
  const bytes = b64ToBytes(b64)
  if (!bytes) return b64 // 不是 base64(个别调用方直接给纯文本):原样返回,绝不因"解码失败"把内容清空
  const headerText = opts.headerText !== undefined ? opts.headerText : splitHeaderText(bytesToText(bytes))
  // 显式编码覆盖二进制判定（与 decodePacketToText 同口径，2026-11-25）
  //   注意 `explicitCs` 非空时**完全跳过**二进制判定（含魔数检查）——用户手动指定了编码就以用户为准。
  const localCS = String(opts.charset || '').trim()
  const explicitCs = resolveExplicitCharset(localCS)
  const forceBinaryByChoice = isLocalBinaryChoice(localCS) || (isBinaryCharset(pageEncoding.value) && !charsetForTextDecode(localCS))
  if (forceBinaryByChoice) return bytesToText(bytes)
  if (!explicitCs && looksBinary(bytes, headerText)) return bytesToText(bytes)

  const tryDecode = (enc: string): string | null => {
    if (!enc) return null
    try { return new TextDecoder(enc).decode(bytes) } catch { return null }
  }

  // ① 显式选择(与编码链同口径：本包本侧 > 设置>页面编码)
  //   `explicitCs` 已在上方算好并做过"跳过二进制判定"；这里必须**先**用它，
  //   不能用未过滤的 `pageEncoding.value`（否则全局选了'二进制'会走进 TextDecoder('二进制') 异常分支）。
  if (explicitCs) {
    const t = tryDecode(explicitCs)
    if (t !== null) return t
  }
  const host = opts.host || ''
  // ② 本包协议头声明的 charset（登记域名表；响应头优先于请求头）
  const hcName = normalizeCharset(headerCharsetOf(headerText))
  if (hcName) {
    rememberDomainCharset(host, hcName, opts.side === 'request' ? 1 : 3)
    const hc = tryDecode(hcName)
    if (hc !== null) return hc
  }
  // ③ 本包 HTML meta 声明(被动流量里 JSON/图片响应常无 meta;有就用最准；登记域名表)
  const head = bytesToText(bytes.subarray(0, 40960))
  const mc = normalizeCharset(head.match(/<meta[^>]*charset=["']?([\w-]+)/i)?.[1] || '')
  if (mc) {
    rememberDomainCharset(host, mc, 2)
    const metaText = tryDecode(mc)
    if (metaText !== null) return metaText
  }
  // ④ 域名表兜底：同域名其它报文声明过编码（无声明页面不再乱码）
  const domainCs = getDomainCharset(host)
  if (domainCs) {
    const t = tryDecode(domainCs)
    if (t !== null) return t
  }
  // ⑤ 编辑器链路探测到的编码(行上的 detectedCharset;Auto=未探测到,跳过)
  const hint = normalizeCharset(opts.charsetHint || '')
  if (hint && !/^AUTO$/i.test(hint)) {
    const t = tryDecode(hint)
    if (t !== null) return t
  }
  // ⑥ 默认 UTF-8(严格):失败说明不是 UTF-8 又没有可用声明 → latin1 兜底(不丢字节)
  try { return new TextDecoder('utf-8', { fatal: true }).decode(bytes) } catch { return bytesToText(bytes) }
}

// 编辑态文本 → 发送字节:Hex/二进制编辑按 latin1 逐字节还原;文本编辑按装载时的同一
// 编码编码回去(字节闭环);探测失败/未探测到时按 UTF-8
export async function encodePacketFromText(
    text: string,
    opts: { charset?: string; binary?: boolean; viaHex?: boolean; headerText?: string } = {}
): Promise<Uint8Array> {
  if (opts.binary || opts.viaHex) return textToBytes(text)
  const headerText = opts.headerText !== undefined ? opts.headerText : splitHeaderText(text)
  let bytes: Uint8Array | null = null
  try {
    const enc = normalizeCharset(opts.charset || '')
    if (!enc || enc === 'AUTO' || enc === 'UTF-8') {
      bytes = new TextEncoder().encode(text)
    } else {
      bytes = await AutoToEncode(text, enc, headerText)
    }
  } catch { /* 落入 UTF-8 兜底 */ }
  if (!bytes || bytes.length === 0) bytes = new TextEncoder().encode(text)
  return bytes
}
