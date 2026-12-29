/**
 * 扫描URL 批量导入 / 导出的格式层（2026-12-14）
 *
 * ## 为什么要有这一层
 * 用户口径（本次需求原文）：
 *   "拖动文件进入的时候根本不会把文件导入到列表 …… 拖文件进来的时候应该类似鼠标右键 批量导入URL，
 *    并且导入的 URL 应该自动格式化为和 mitm 抓到的流量包格式是一样的：Domain 字段 = 协议+域名+端口，
 *    URL 字段 = 不带域名、也不带 http://、https:// 的路径。否则经常出现各种奇怪的 bug
 *    （比如鼠标右键重新请求时拼接就有 bug）。右键导出应该新增导出为 xlsx；批量导入要能识别
 *    导出的格式（导出→导入必须闭环），也要支持纯 URL 的 txt。"
 *
 * ## 字段口径（与控制器 common.FormatURL / PASSIVE 抓包同构，见 CLAUDE.md 3.768）
 *   Domain : `scheme://host[:port]`，**结尾不带 /**（无默认端口时不写端口）
 *   URL    : 路径 + query + fragment，**必以 / 开头**（根路径就是 `/`），不含域名与协议
 * 手工导入的包没有域名、原始报文、请求头，GUI 显示列要从 Domain/URL 推导（见 resolveRowUrlFields）。
 *
 * ## 导入格式识别（按扩展名 + 内容嗅探，可自动互认）
 *   1. 纯 URL 文本（.txt / .list / 无扩展名）：每行一个 URL；
 *   2. JSON：本模块 `rowsToJson` 导出的"完整字段"数组（`raw_export.json`）或"显示列"数组（`export.json`）；
 *   3. CSV：本模块 `rowsToCsv` 导出的文件；
 *   4. XLSX：本模块 `buildXlsx` 导出的 `.xlsx`（ZIP + minimal OOXML，零第三方依赖）。
 * 四种导出都能被导入还原 —— 这是闭环要求，改导出列名时必须同步改 `import*` 的取值优先级。
 *
 * ## 纯函数约定
 * 本模块不碰 `document` / `window` / Vue，只有 `inflateRaw` 需要注入（单测传 Node 的 zlib），
 * 便于 `node --experimental-strip-types` 直接单测。
 */

// ================================================================
// 类型
// ================================================================

/** 规范化后的 URL 三元组（FormatUrlParts 产物） */
export interface UrlParts {
  /** `scheme://host[:port]`，不带结尾 `/` */
  domain: string
  /** `/path?query#fragment`，必以 `/` 开头 */
  url: string
  /** 完整地址 = domain + url */
  fullUrl: string
}

/** 导入解析出的一条记录（字段可能来自任一种导出格式，缺什么就空什么） */
export interface ImportedUrlRecord {
  /** 完整地址（优先） */
  fullUrl?: string
  /** 抓包口径的 Domain（协议+域名+端口） */
  domain?: string
  /** 抓包口径的路径（不含域名与协议） */
  path?: string
  /** 来自完整 JSON 导出时的整行对象（保留全部字段，便于将来还原方法/报文等） */
  row?: Record<string, any>
}

/** 导出列（CSV / XLSX 共用，顺序即列序） */
export interface ExportColumn {
  key: string
  /** 取不到值时的表头名（语言无关的兜底；GUI 传入本地化表头） */
  title: string
  /** 单元格取值 */
  value: (row: any) => string | number
}

// ================================================================
// URL 规范化
// ================================================================

/** 裸协议词不能被当成主机（否则 `http` → `https://http`，与控制器是同一处护栏） */
const PROTOCOL_KEYWORDS = new Set(['http', 'https', 'ws', 'wss', 'ftp', 'file', 'about', 'chrome'])

const SCHEME_RE = /^[a-z][a-z0-9+.-]*:\/\//i

/**
 * 把任意形态的地址规范成抓包同构的 (domain, url, fullUrl)。
 *
 * 支持的输入：
 *   - 完整 URL：`https://a.com:8443/x?y=1`、`http://a.com`、`HTTPS://A.COM/`
 *   - 协议相对：`//a.com/x`
 *   - 缺协议：`a.com/x`、`a.com:8080/x`（补 `https://`，与控制器 FormatURL 默认一致）
 *   - 带首尾空白/引号、行尾逗号（CSV 残留）：自动剥掉
 * 不支持的输入（返回 null）：空、相对路径 `/x`、协议关键字、只有查询串。
 */
export function formatUrlParts(raw: unknown, defaultScheme = 'https'): UrlParts | null {
  if (raw === null || raw === undefined) return null
  let s = String(raw).trim()
  if (!s) return null

  // 首尾引号 / 尖括号 / 行尾逗号（CSV 残留）；引号只剥首尾，不去掉 URL 内部的引号
  const quoteStripped = s.replace(/^[<"'`]+/, '').replace(/[>"'`]+$/, '').replace(/[,;]$/, '').trim()
  if (quoteStripped) s = quoteStripped
  if (!s) return null
  // 行内空白（xlsx 粘贴常见的 `http://a.com /x`）：**只剔除 ASCII 空白**，中文先判掉，
  // 不能把 `这是说明文字` 拼成 `这是说明文字` 再当主机（真实事故：IDN 编码成了 xn--）。
  // 显式写了协议的行放行（URL 内部可能真有中文路径/全角字符），交给 URL 解析器判定
  if (!SCHEME_RE.test(s) && /[^\x21-\x7e]/.test(s)) return null
  if (/\s/.test(s)) s = s.replace(/\s+/g, '')

  if (s.startsWith('//')) s = `${defaultScheme}:${s}`
  else if (!SCHEME_RE.test(s)) {
    // 相对路径 / 纯查询串 / 纯锚点不是主机
    if (/^[/?#]/.test(s)) return null
    // 裸协议词 / 半截协议行（`http`、`https:`）
    if (PROTOCOL_KEYWORDS.has(s.replace(/:$/, '').toLowerCase())) return null
    s = `${defaultScheme}://${s}`
  }

  let u: URL
  try {
    u = new URL(s)
  } catch {
    return null
  }
  if (!u.hostname) return null
  if (PROTOCOL_KEYWORDS.has(u.hostname.toLowerCase())) return null
  // 主机名至少得像主机：字母/数字开头、只含 [a-z0-9.-_]（纯数字主机由 new URL 归一成 IP，形态同样成立）
  if (!/^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$/i.test(u.hostname)) return null

  const scheme = u.protocol.replace(/:$/, '').toLowerCase()
  if (scheme !== 'http' && scheme !== 'https') return null // ws/wss 属于另一个页签，这里只收 HTTP(S)

  // URL.host 会自动去掉默认端口（80/443），满足"无默认端口时不写端口"
  const domain = `${scheme}://${u.host.toLowerCase()}`
  const query = u.search // 已带 '?'
  const hash = u.hash // 已带 '#'
  // pathname 对 http(s) 至少是 '/'，且浏览器已规范化（不会出现 `//a//b` 之外的多余形态）
  const path = `${u.pathname || '/'}${query}${hash}`
  return { domain, url: path, fullUrl: domain + path }
}

/**
 * 规范化成 `domain + url` 的完整地址（严格于原 `buildFullURL`）。
 * 失败返回 ''（调用方按空行丢弃）。
 */
export function canonicalFullUrl(raw: unknown, defaultScheme?: string): string {
  return formatUrlParts(raw, defaultScheme)?.fullUrl || ''
}

/**
 * 规范化 `Domain + 相对路径` 两个字段拼成完整地址。
 * 专治"Domain 字段没协议、URL 字段却带了协议"这类历史脏数据（原 buildFullURL 只判断
 * `r.URL` 是否以 http(s):// 开头，命中就直接返回带域名+协议的 URL → 下游再拼一次 Domain
 * 就变成 `https://a.com/https://a.com/x`）。
 */
export function canonicalJoin(domain: unknown, path: unknown, defaultScheme?: string): string {
  const d = domain === null || domain === undefined ? '' : String(domain).trim()
  const p0 = path === null || path === undefined ? '' : String(path).trim()
  // 路径本身是完整地址（历史脏数据：Domain 无协议 / URL 列却存了 `https://a.com/x`）：
  // 以它为准、忽略 domain，否则拼出 `https://a.com/https://a.com/x`（用户报障的"重新请求拼接 bug"）
  if (SCHEME_RE.test(p0) || p0.startsWith('//')) return canonicalFullUrl(p0, defaultScheme)
  // domain + 相对路径：直接交给 URL 解析器（它会把 `y` 解析成相对路径、`/y` 解析成绝对路径，
  // 与浏览器语义一致；不能只认前导 '/'，历史导出里存在不带前导 '/' 的 URL 列）
  if (d) {
    const rel = String(path ?? '').trim().replace(/^\/+/, '')
    const joined = canonicalFullUrl(`${d.replace(/\/+$/, '')}/${rel}`, defaultScheme)
    if (joined) return joined
  }

  const p = p0
  if (!d) return '' // 只有相对路径、没有域名：无从拼，丢弃

  // 去掉 domain 结尾的 '/' 与 path 开头重复的 '/'，避免 `https://a.com//x`
  const base = canonicalFullUrl(d, defaultScheme)
  if (!base) {
    // Domain 可能是协议+域名，也可能是裸域名；canonicalFullUrl 都能接住，接不住说明确实无效
    return ''
  }
  const baseParts = formatUrlParts(base, defaultScheme)
  if (!baseParts) return ''
  const rel = p ? (p.startsWith('/') ? p : '/' + p) : '/'
  return canonicalFullUrl(baseParts.domain + rel, defaultScheme)
}

// ================================================================
// 导入解析
// ================================================================

/** 兼容旧导出（`TLS` 为 'HTTPS' 或 legacy 的 'true'）在缺协议时判断 scheme */
function schemeFromRow(row: Record<string, any>): string {
  const tls = String(row.TLS ?? row.tls ?? '').toLowerCase()
  if (tls === 'https' || tls === 'true' || tls === '1') return 'https'
  if (tls === 'http') return 'http'
  return 'https'
}

/** 从一整行对象（任意导出格式的行）里取出地址 —— 取值优先级就是"完整 → 分段" */
export function recordFromRow(row: Record<string, any>): ImportedUrlRecord | null {
  if (!row || typeof row !== 'object') return null
  const pick = (...keys: string[]): string => {
    for (const k of keys) {
      const v = row[k]
      if (v !== null && v !== undefined && String(v).trim() !== '') return String(v).trim()
    }
    return ''
  }

  const domain = pick('Domain', 'domain')
  const path = pick('URL', 'Url', 'url', 'path', 'Path', 'uri', 'Uri')
  const scheme = schemeFromRow(row)

  // ① 完整地址列（完整 JSON 导出里的 FullUrl 之类）
  const full = pick('FullUrl', 'FullURL', 'fullUrl', 'requestUrl', 'RequestUrl')
  if (full) {
    const parts = formatUrlParts(full, scheme)
    if (parts) return { ...parts, row }
  }

  // ② Domain + URL 两列（抓包口径；Domain 可能有/无协议，URL 可能有/无前导 /）
  if (domain) {
    const joined = canonicalJoin(domain, path, scheme)
    const parts = joined ? formatUrlParts(joined, scheme) : null
    if (parts) return { ...parts, row }
  }

  // ③ 只有 URL 一列且它是完整地址（旧版手写的 JSON / 用户自己造的表格）
  if (path) {
    const parts = formatUrlParts(path, scheme)
    if (parts) return { ...parts, row }
  }

  return null
}

/** 行对象里是否有"像导出行"的字段（用于识别 JSON 导出） */
function looksLikeExportRow(row: any): boolean {
  if (!row || typeof row !== 'object' || Array.isArray(row)) return false
  const keys = Object.keys(row)
  return keys.some((k) => ['Domain', 'domain', 'URL', 'url', 'Url', 'IdeTraffic'].includes(k))
}

/**
 * JSON 导入：接受
 *   - 数组：`[{Domain, URL, ...}]`（显示列导出 / 完整字段导出）或 `["http://a.com/x", ...]`；
 *   - 对象：`{UrlData: [...]}`（控制器 taskUrls 回包形态）/ `{urls: [...]}` / 单行对象。
 */
export function importFromJsonText(text: string): ImportedUrlRecord[] {
  let data: any
  try {
    data = JSON.parse(text.replace(/^\uFEFF/, ''))
  } catch {
    return []
  }
  let list: any[] = []
  if (Array.isArray(data)) list = data
  else if (data && typeof data === 'object') {
    const arr = data.UrlData ?? data.urls ?? data.Urls ?? data.data ?? data.list ?? data.rows
    if (Array.isArray(arr)) list = arr
    else if (looksLikeExportRow(data)) list = [data]
  }

  const out: ImportedUrlRecord[] = []
  for (const item of list) {
    if (typeof item === 'string') {
      const parts = formatUrlParts(item)
      if (parts) out.push({ ...parts })
      continue
    }
    if (!looksLikeExportRow(item)) continue
    const rec = recordFromRow(item)
    if (rec) out.push(rec)
  }
  return out
}

// ----------------------------------------------------------------
// CSV
// ----------------------------------------------------------------

/** CSV 单字段转义（RFC4180：含分隔符/引号/换行时加引号，内部引号翻倍） */
export function csvCell(value: unknown): string {
  const s = value === null || value === undefined ? '' : String(value)
  return /[",\r\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s
}

/** 行对象数组 → CSV 文本 */
export function rowsToCsv(rows: any[], columns: ExportColumn[]): string {
  const head = columns.map((c) => csvCell(c.title)).join(',')
  const body = rows.map((r) => columns.map((c) => csvCell(c.value(r))).join(','))
  return [head, ...body].join('\r\n')
}

/**
 * CSV → 行对象数组（带引号跨行的解析，不用正则 split，避免正文含逗号/换行时错列）。
 * 返回 `null` 表示"这不是 CSV"（无法探测出表头）。
 */
export function parseCsv(text: string): Record<string, string>[] | null {
  const src = text.replace(/^\uFEFF/, '')
  const rows: string[][] = []
  let field = ''
  let row: string[] = []
  let quoted = false
  for (let i = 0; i < src.length; i++) {
    const ch = src[i]
    if (quoted) {
      if (ch === '"') {
        if (src[i + 1] === '"') {
          field += '"'
          i++
        } else quoted = false
      } else field += ch
      continue
    }
    if (ch === '"') quoted = true
    else if (ch === ',') {
      row.push(field)
      field = ''
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && src[i + 1] === '\n') i++
      row.push(field)
      rows.push(row)
      row = []
      field = ''
    } else field += ch
  }
  if (field !== '' || row.length) {
    row.push(field)
    rows.push(row)
  }

  const nonEmpty = rows.filter((r) => r.some((c) => c.trim() !== ''))
  if (!nonEmpty.length) return null
  const header = nonEmpty[0].map((h) => h.trim())
  // 表头必须包含已知列名，否则当普通文本处理（纯 URL 的 txt 里出现逗号时不会误判）
  const known = ['Domain', 'domain', 'URL', 'url', 'IdeTraffic', 'Method', 'StatusCode', 'Title']
  if (!header.some((h) => known.includes(h))) return null

  return nonEmpty.slice(1).map((cells) => {
    const obj: Record<string, string> = {}
    header.forEach((h, idx) => {
      obj[h] = cells[idx] ?? ''
    })
    return obj
  })
}

/** CSV 导入 */
export function importFromCsvText(text: string): ImportedUrlRecord[] {
  const rows = parseCsv(text)
  if (!rows) return []
  const out: ImportedUrlRecord[] = []
  for (const r of rows) {
    const rec = recordFromRow(r)
    if (rec) out.push(rec)
  }
  return out
}

/**
 * 纯 URL 文本导入：逐行，跳过空行与 `#` 注释；每行按 urlImport 规则规范化。
 * 为了容错，一行可以是 `http://a.com/x`，也可以是 `a.com:8080/x`。
 */
export function importFromUrlText(text: string, defaultScheme?: string): ImportedUrlRecord[] {
  const out: ImportedUrlRecord[] = []
  for (const line of String(text).replace(/^\uFEFF/, '').split(/\r?\n|\r/)) {
    const s = line.trim()
    if (!s || s.startsWith('#')) continue
    const parts = formatUrlParts(s, defaultScheme)
    if (parts) out.push({ ...parts })
  }
  return out
}

/** 去重（按完整地址、大小写不敏感）；保持首次出现顺序 */
export function dedupeRecords(records: ImportedUrlRecord[]): ImportedUrlRecord[] {
  const seen = new Set<string>()
  const out: ImportedUrlRecord[] = []
  for (const r of records) {
    const key = (r.fullUrl || '').toLowerCase()
    if (!key || seen.has(key)) continue
    seen.add(key)
    out.push(r)
  }
  return out
}

// ----------------------------------------------------------------
// XLSX（ZIP + minimal OOXML；零依赖，纯 JS）
// ----------------------------------------------------------------

/** CRC32 查表（ZIP 必需） */
const CRC_TABLE = (() => {
  const t = new Uint32Array(256)
  for (let n = 0; n < 256; n++) {
    let c = n
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    t[n] = c >>> 0
  }
  return t
})()

export function crc32(bytes: Uint8Array): number {
  let c = 0xffffffff
  for (let i = 0; i < bytes.length; i++) c = CRC_TABLE[(c ^ bytes[i]) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

const utf8 = (s: string): Uint8Array => new TextEncoder().encode(s)

/** 单个 ZIP 条目（store 或 deflate） */
export interface ZipEntry {
  name: string
  data: Uint8Array
  /** 预压缩数据（有则用，method=8） */
  deflated?: Uint8Array
}

/** 生成 ZIP 字节（method 0=store / 8=deflate，本地头 + 中央目录 + EOCD，无 zip64） */
export function buildZip(entries: ZipEntry[], dosTime = 0x6000, dosDate = 0x5821): Uint8Array {
  const enc = utf8
  const chunks: Uint8Array[] = []
  const central: Uint8Array[] = []
  let offset = 0

  for (const e of entries) {
    const nameBytes = enc(e.name)
    const data = e.data
    const body = e.deflated ?? data
    const method = e.deflated ? 8 : 0
    const crc = crc32(data)

    const local = new Uint8Array(30 + nameBytes.length)
    const lv = new DataView(local.buffer)
    lv.setUint32(0, 0x04034b50, true) // sig
    lv.setUint16(4, 20, true) // version needed
    lv.setUint16(6, 0x0800, true) // flags: UTF-8 文件名
    lv.setUint16(8, method, true)
    lv.setUint16(10, dosTime, true)
    lv.setUint16(12, dosDate, true)
    lv.setUint32(14, crc, true)
    lv.setUint32(18, body.length, true)
    lv.setUint32(22, data.length, true)
    lv.setUint16(26, nameBytes.length, true)
    lv.setUint16(28, 0, true)
    local.set(nameBytes, 30)

    chunks.push(local, body)

    const cen = new Uint8Array(46 + nameBytes.length)
    const cv = new DataView(cen.buffer)
    cv.setUint32(0, 0x02014b50, true) // sig
    cv.setUint16(4, 20, true) // version made by
    cv.setUint16(6, 20, true) // version needed
    cv.setUint16(8, 0x0800, true)
    cv.setUint16(10, method, true)
    cv.setUint16(12, dosTime, true)
    cv.setUint16(14, dosDate, true)
    cv.setUint32(16, crc, true)
    cv.setUint32(20, body.length, true)
    cv.setUint32(24, data.length, true)
    cv.setUint16(28, nameBytes.length, true)
    cv.setUint16(30, 0, true)
    cv.setUint16(32, 0, true)
    cv.setUint16(34, 0, true)
    cv.setUint16(36, 0, true)
    cv.setUint32(38, 0, true)
    cv.setUint32(42, offset, true)
    cen.set(nameBytes, 46)
    central.push(cen)

    offset += local.length + body.length
  }

  const centralSize = central.reduce((n, c) => n + c.length, 0)
  const eocd = new Uint8Array(22)
  const ev = new DataView(eocd.buffer)
  ev.setUint32(0, 0x06054b50, true)
  ev.setUint16(8, entries.length, true)
  ev.setUint16(10, entries.length, true)
  ev.setUint32(12, centralSize, true)
  ev.setUint32(16, offset, true)

  const total = offset + centralSize + eocd.length
  const out = new Uint8Array(total)
  let p = 0
  for (const c of chunks) {
    out.set(c, p)
    p += c.length
  }
  for (const c of central) {
    out.set(c, p)
    p += c.length
  }
  out.set(eocd, p)
  return out
}

/** 读 ZIP：先找中央目录，再按 name 顺序返回（支持 store/deflate） */
export function readZip(
  bytes: Uint8Array,
  inflateRaw: (data: Uint8Array) => Uint8Array,
): ZipEntry[] {
  const dv = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength)
  // 从尾部找 EOCD（容忍 22 字节注释）
  let eocd = -1
  for (let i = bytes.length - 22; i >= 0 && i >= bytes.length - 22 - 0xffff; i--) {
    if (dv.getUint32(i, true) === 0x06054b50) {
      eocd = i
      break
    }
  }
  if (eocd < 0) throw new Error('EOCD not found')
  const count = dv.getUint16(eocd + 10, true)
  let p = dv.getUint32(eocd + 16, true)
  const entries: ZipEntry[] = []
  for (let i = 0; i < count; i++) {
    if (dv.getUint32(p, true) !== 0x02014b50) throw new Error('bad central header')
    const method = dv.getUint16(p + 10, true)
    const compSize = dv.getUint32(p + 20, true)
    const nameLen = dv.getUint16(p + 28, true)
    const extraLen = dv.getUint16(p + 30, true)
    const commentLen = dv.getUint16(p + 32, true)
    const localOff = dv.getUint32(p + 42, true)
    const name = new TextDecoder().decode(bytes.subarray(p + 46, p + 46 + nameLen))
    p += 46 + nameLen + extraLen + commentLen

    if (dv.getUint32(localOff, true) !== 0x04034b50) throw new Error('bad local header')
    const lNameLen = dv.getUint16(localOff + 26, true)
    const lExtraLen = dv.getUint16(localOff + 28, true)
    const start = localOff + 30 + lNameLen + lExtraLen
    const raw = bytes.subarray(start, start + compSize)
    entries.push({
      name,
      data: method === 0 ? raw.slice() : inflateRaw(raw),
      deflated: method === 8 ? raw.slice() : undefined,
    })
  }
  return entries
}

const XML_ESC: Record<string, string> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&apos;',
}

function xmlEsc(s: string): string {
  return s.replace(/[&<>"']/g, (c) => XML_ESC[c])
}

/** 去掉 XML 1.0 不允许的控制字符（其它非法字符保留，Excel 会忽略该错误） */
function xmlClean(s: string): string {
  return s.replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f]/g, '')
}

/** 列号 → 字母（0 → A，26 → AA） */
export function colLetter(index: number): string {
  let n = index + 1
  let s = ''
  while (n > 0) {
    const m = (n - 1) % 26
    s = String.fromCharCode(65 + m) + s
    n = Math.floor((n - 1) / 26)
  }
  return s
}

export interface XlsxSheet {
  name: string
  header: string[]
  rows: (string | number)[][]
  /** 列宽（字符数），按列序可缺省 */
  widths?: number[]
}

/** 生成单 sheet 的 xlsx（minimal OOXML；可选 deflate，默认 store 保证零依赖） */
export function buildXlsx(sheets: XlsxSheet[]): Uint8Array {
  const now = new Date()
  const iso = now.toISOString().replace(/\.\d+Z$/, 'Z')

  // ── [Content_Types].xml ──
  const sheetOverrides = sheets
    .map((_, i) => `<Override PartName="/xl/worksheets/sheet${i + 1}.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`)
    .join('')
  const contentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>${sheetOverrides}<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/><Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/><Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/></Types>`

  const rootRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/><Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/></Relationships>`

  const cleanNames = sheets.map((s, i) => {
    let n = (s.name || `Sheet${i + 1}`).replace(/[\\/?*[\]:]/g, '_').slice(0, 31)
    if (!n) n = `Sheet${i + 1}`
    return n
  })

  const workbook = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>${cleanNames
    .map((n, i) => `<sheet name="${xmlEsc(n)}" sheetId="${i + 1}" r:id="rId${i + 1}"/>`)
    .join('')}</sheets></workbook>`

  const workbookRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">${sheets
    .map((_, i) => `<Relationship Id="rId${i + 1}" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet${i + 1}.xml"/>`)
    .join('')}<Relationship Id="rId${sheets.length + 1}" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`

  const styles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`

  const core = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:creator>TestSecScan</dc:creator><dcterms:created xsi:type="dcterms:W3CDTF">${iso}</dcterms:created><dcterms:modified xsi:type="dcterms:W3CDTF">${iso}</dcterms:modified></cp:coreProperties>`

  const app = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>TestSecScan</Application></Properties>`

  const sheetXml = sheets.map((s) => {
    const widths = s.header.map((_, i) => `<col min="${i + 1}" max="${i + 1}" width="${Math.max(6, Math.min(80, Number(s.widths?.[i]) || Math.max(10, Math.min(60, String(s.header[i] ?? '').length + 2))))}" customWidth="1"/>`).join('')
    const mkRow = (cells: (string | number)[], r: number, style: number) => {
      const tds = cells.map((v, c) => {
        const ref = `${colLetter(c)}${r}`
        const st = style ? ` s="${style}"` : ''
        if (typeof v === 'number' && Number.isFinite(v)) return `<c r="${ref}"${st}><v>${v}</v></c>`
        const text = xmlClean(xmlEsc(v === undefined || v === null ? '' : String(v)))
        return text === '' ? `<c r="${ref}"${st}/>` : `<c r="${ref}"${st} t="inlineStr"><is><t xml:space="preserve">${text}</t></is></c>`
      })
      return `<row r="${r}">${tds.join('')}</row>`
    }
    const rows = [mkRow(s.header, 1, 1), ...s.rows.map((r, i) => mkRow(r, i + 2, 0))].join('')
    return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><cols>${widths}</cols><sheetData>${rows}</sheetData></worksheet>`
  })

  const entries: ZipEntry[] = [
    { name: '[Content_Types].xml', data: utf8(contentTypes) },
    { name: '_rels/.rels', data: utf8(rootRels) },
    { name: 'docProps/core.xml', data: utf8(core) },
    { name: 'docProps/app.xml', data: utf8(app) },
    { name: 'xl/workbook.xml', data: utf8(workbook) },
    { name: 'xl/_rels/workbook.xml.rels', data: utf8(workbookRels) },
    { name: 'xl/styles.xml', data: utf8(styles) },
    ...sheetXml.map((xml, i) => ({ name: `xl/worksheets/sheet${i + 1}.xml`, data: utf8(xml) })),
  ]
  return buildZip(entries)
}

/**
 * 读 xlsx 第一个 sheet → 行对象数组（表头为第一行）。
 * `inflateRaw` 由调用方注入（浏览器：`new DecompressionStream('deflate-raw')`；Node：`zlib.inflateRawSync`），
 * 这样本模块保持零依赖、可在单测里跑。
 */
export function xlsxToRows(bytes: Uint8Array, inflateRaw: (data: Uint8Array) => Uint8Array): Record<string, string>[] {
  const files = readZip(bytes, inflateRaw)
  const byName = new Map(files.map((f) => [f.name, f]))
  const dec = new TextDecoder('utf-8')
  const sharedXml = byName.get('xl/sharedStrings.xml')
  const shared: string[] = sharedXml ? parseSharedStrings(dec.decode(sharedXml.data)) : []

  const sheetNames = [...byName.keys()].filter((n) => /^xl\/worksheets\/sheet\d+\.xml$/.test(n)).sort()
  if (!sheetNames.length) throw new Error('no worksheet')
  const sheetXml = dec.decode(byName.get(sheetNames[0])!.data)
  const grid = parseSheetGrid(sheetXml, shared)
  if (!grid.length) return []

  const header = grid[0].map((c) => String(c ?? '').trim())
  return grid.slice(1)
    .map((cells) => {
      const obj: Record<string, string> = {}
      header.forEach((h, i) => {
        obj[h] = cells[i] === undefined || cells[i] === null ? '' : String(cells[i])
      })
      return obj
    })
    .filter((o) => Object.values(o).some((v) => String(v).trim() !== ''))
}

// ================================================================
// 极简 OOXML 读取（只支持 inlineStr / sharedStr / 数值；够读回本模块产出的文件与 Excel 的常规导出）
// ================================================================

function decodeXmlEntities(s: string): string {
  return s
    .replace(/&#x([0-9a-fA-F]+);/g, (_, h) => String.fromCodePoint(parseInt(h, 16)))
    .replace(/&#(\d+);/g, (_, d) => String.fromCodePoint(parseInt(d, 10)))
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&apos;/g, "'")
    .replace(/&amp;/g, '&')
}

function parseSharedStrings(xml: string): string[] {
  const out: string[] = []
  const re = /<si\b[^>]*>([\s\S]*?)<\/si>/g
  let m: RegExpExecArray | null
  while ((m = re.exec(xml))) {
    // 富文本（<r><t>…</t></r>）拼接所有 <t>
    const ts = [...m[1].matchAll(/<t\b[^>]*>([\s\S]*?)<\/t>/g)].map((x) => decodeXmlEntities(x[1]))
    out.push(ts.join(''))
  }
  return out
}

/** "A1" → 0；"AB2" → 27 */
export function cellColIndex(ref: string): number {
  const letters = (ref.match(/^[A-Z]+/i) || [''])[0].toUpperCase()
  let n = 0
  for (let i = 0; i < letters.length; i++) n = n * 26 + (letters.charCodeAt(i) - 64)
  return n - 1
}

function parseSheetGrid(xml: string, shared: string[]): (string | number)[][] {
  const grid: (string | number)[][] = []
  const rowRe = /<row\b[^>]*>([\s\S]*?)<\/row>/g
  let rm: RegExpExecArray | null
  while ((rm = rowRe.exec(xml))) {
    const cells: (string | number)[] = []
    const cellRe = /<c\b([^>]*?)(?:\/>|>([\s\S]*?)<\/c>)/g
    let cm: RegExpExecArray | null
    while ((cm = cellRe.exec(rm[1]))) {
      const attrs = cm[1] || ''
      const inner = cm[2] || ''
      const ref = (attrs.match(/\br="([A-Z]+\d+)"/i) || [])[1]
      const col = ref ? cellColIndex(ref) : cells.length
      const type = (attrs.match(/\bt="([^"]+)"/) || [])[1] || ''

      let value: string | number = ''
      if (type === 'inlineStr') {
        value = [...inner.matchAll(/<t\b[^>]*>([\s\S]*?)<\/t>/g)].map((x) => decodeXmlEntities(x[1])).join('')
      } else {
        const vm = inner.match(/<v>([\s\S]*?)<\/v>/)
        const raw = vm ? decodeXmlEntities(vm[1]) : ''
        if (type === 's') value = shared[Number(raw)] ?? ''
        else if (type === 'str' || type === 'e') value = raw
        else value = raw === '' ? '' : Number(raw)
        if (type === 'b') value = raw === '1' ? 'TRUE' : 'FALSE'
      }
      while (cells.length < col) cells.push('')
      cells[col] = value
    }
    grid.push(cells)
  }
  return grid
}

// ================================================================
// 统一入口：按文件内容自动识别格式
// ================================================================

export type ImportFileKind = 'xlsx' | 'json' | 'csv' | 'text'

/** 嗅探文件类型（不去扩展名，纯内容判定，故重命名过的导出文件也能认） */
export function sniffImportKind(bytes: Uint8Array, fileName = ''): ImportFileKind {
  if (bytes.length >= 4 && bytes[0] === 0x50 && bytes[1] === 0x4b && bytes[2] === 0x03 && bytes[3] === 0x04) return 'xlsx'
  const head = new TextDecoder('utf-8').decode(bytes.subarray(0, Math.min(bytes.length, 4096))).replace(/^\uFEFF/, '')
  const trimmed = head.trimStart()
  if (trimmed.startsWith('{') || trimmed.startsWith('[')) return 'json'
  // CSV：首行含已知列名且有逗号
  const firstLine = trimmed.split(/\r?\n/)[0] || ''
  if (firstLine.includes(',') && /(^|,)\s*"?(Domain|domain|URL|url|IdeTraffic|Method)\b/.test(firstLine)) return 'csv'
  if (/\.(csv)$/i.test(fileName)) return 'csv'
  return 'text'
}

/**
 * 统一导入入口：字节 + 文件名 → 规范化后的记录数组（已去重）。
 * `inflateRaw` 仅在 xlsx 时需要。
 */
export function parseImportedFile(
  bytes: Uint8Array,
  fileName: string,
  inflateRaw?: (data: Uint8Array) => Uint8Array,
): { kind: ImportFileKind; records: ImportedUrlRecord[] } {
  const kind = sniffImportKind(bytes, fileName)
  const text = new TextDecoder('utf-8').decode(bytes).replace(/^\uFEFF/, '')
  let records: ImportedUrlRecord[] = []
  if (kind === 'xlsx') {
    if (!inflateRaw) throw new Error('xlsx import requires an inflateRaw implementation')
    const rows = xlsxToRows(bytes, inflateRaw)
    records = rows.map(recordFromRow).filter(Boolean) as ImportedUrlRecord[]
  } else if (kind === 'json') {
    records = importFromJsonText(text)
  } else if (kind === 'csv') {
    records = importFromCsvText(text)
  } else {
    records = importFromUrlText(text)
  }
  return { kind, records: dedupeRecords(records) }
}
