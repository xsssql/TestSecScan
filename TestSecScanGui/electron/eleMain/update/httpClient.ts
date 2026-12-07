/**
 * eleMain/update/httpClient.ts —— 升级模块专用的流式 HTTP(S) 客户端
 *
 * ## 为什么不复用 eleMain/Httprequest.ts
 * 那个客户端是**全缓冲**实现（把响应体读成一个 Buffer 再返回），用于报文重放/插件下载没问题；
 * 但升级包是 200MB~4GB，全缓冲会直接把主进程内存打爆。本模块用 Node 原生 http/https
 * 做真正的流式下载（边收边写盘边算 sha256），内存占用与包体大小无关。
 *
 * ## 已支持
 * - 流式下载 + 增量 sha256 + 进度回调（节流）
 * - 断点续传（Range，复用已存在的 `.part`）
 * - 先写 `.part` 再原子改名（中途失败不会留下半个"看起来完整"的包）
 * - `ignoreCertErrors`（升级服务常用自签 TLS）
 * - HTTP(S) 代理（复用 gui 已有的 http-proxy-agent / https-proxy-agent 依赖）
 * - 响应头超时（连接不上/服务端不理会时给出可读原因）
 */

import fs from 'fs'
import path from 'path'
import http from 'http'
import https from 'https'
import crypto from 'crypto'
import { URL } from 'url'
import { DownloadCancelledError, throwIfCancelled } from './cancel'

/** 请求选项 */
export interface HttpOptions {
  /** 忽略 TLS 证书错误（自签证书场景） */
  ignoreCertErrors?: boolean
  /** 代理地址（http:// 或 socks 之外的 http/https 代理） */
  proxyUrl?: string
  /** 等待响应头的超时（毫秒，默认 30000）；下载正文不设总时限 */
  timeoutMs?: number
  headers?: Record<string, string>
  signal?: AbortSignal
}

/** JSON 请求结果 */
export interface JsonResponse {
  status: number
  headers: http.IncomingHttpHeaders
  body: Buffer
}

/** 下载选项 */
export interface DownloadOptions extends HttpOptions {
  /** 期望大小（用于进度分母；0/未提供时按响应头 Content-Length 推断） */
  expectedSize?: number
  /** 允许复用已存在的 `.part` 续传 */
  resume?: boolean
  /**
   * 断点续传的**归属标识**（2026-11-05）：传清单里的 sha256。
   *
   * 为什么不能只用一个固定的 `<dest>.part`：同一个版本号可能被重新打包上传
   * （1.4.5 换包），旧 `.part` 的前半段属于旧内容，续传拼出来的必然 hash 不符。
   * 把 sha256 写进 `.part` 文件名后，云端 hash 一变就找不到旧 part，自然从头下载。
   */
  resumeKey?: string
  /** 期望的完整文件 sha256（与 resumeKey 配合：part 已完整时直接校验并落盘，不再发 Range） */
  expectedSha256?: string
  /** 进度回调（已收字节 / 总字节或 -1） */
  onProgress?: (received: number, total: number) => void
  /** 进度回调节流间隔（毫秒，默认 400） */
  progressIntervalMs?: number
  /** 计算 sha256（默认 true） */
  computeSha256?: boolean
}

/** 下载结果 */
export interface DownloadResult {
  status: number
  size: number
  sha256: string
  /** 本次是否走了续传（调试/诊断用） */
  resumedFrom: number
}

/** 下载期间出错（带 HTTP 状态码便于上层判断） */
export class HttpStatusError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.name = 'HttpStatusError'
    this.status = status
  }
}

/** 计算 Buffer 的 sha256 十六进制 */
export function sha256Hex(data: Buffer | string): string {
  return crypto.createHash('sha256').update(data).digest('hex')
}

/** 流式计算文件的 sha256（十六进制小写） */
export async function sha256File(filePath: string): Promise<string> {
  return await new Promise<string>((resolve, reject) => {
    const h = crypto.createHash('sha256')
    const rs = fs.createReadStream(filePath)
    rs.on('data', (c: Buffer | string) => h.update(c))
    rs.on('error', reject)
    rs.on('end', () => resolve(h.digest('hex')))
  })
}

/** 校验文件 sha256 是否与期望一致（大小写不敏感） */
export async function verifyFileSha256(filePath: string, expected: string): Promise<boolean> {
  if (!expected) return false
  const got = await sha256File(filePath)
  return got === expected.trim().toLowerCase()
}

/**
 * GET 一个 JSON/文本接口，读满响应体后返回。
 * 仅用于体积很小的响应（清单/公钥），**不要**用来下载升级包。
 */
export async function fetchJson(url: string, opts: HttpOptions = {}): Promise<JsonResponse> {
  const res = await requestStream(url, { ...opts, headers: { Accept: 'application/json', ...(opts.headers || {}) } })
  const chunks: Buffer[] = []
  let total = 0
  const maxBytes = 8 * 1024 * 1024 // 清单是 KB 级；超过 8MB 说明拿到的东西不对
  await new Promise<void>((resolve, reject) => {
    res.stream.on('data', (c: Buffer) => {
      total += c.length
      if (total > maxBytes) {
        res.stream.destroy()
        reject(new Error(`响应体超过 ${maxBytes} 字节，疑似不是清单接口`))
        return
      }
      chunks.push(c)
    })
    res.stream.on('error', reject)
    res.stream.on('end', resolve)
  })
  return { status: res.status, headers: res.headers, body: Buffer.concat(chunks) }
}

/** `.part` 路径（resumeKey 存在时按 hash 隔离，见 DownloadOptions.resumeKey 说明） */
export function downloadPartPath(dest: string, resumeKey?: string): string {
  return resumeKey ? `${dest}.${resumeKey}.part` : `${dest}.part`
}

/**
 * 删除某个目标文件的所有下载中间产物（正式文件 + 所有 `.part`）。
 *
 * 换包/校验失败时必须连 `.part` 一起清：只删正式文件、留着旧 part，
 * 下次可能又拿旧内容去续传。
 */
export function cleanupDownloadArtifacts(dest: string): void {
  try { fs.rmSync(dest, { force: true }) } catch { /* ignore */ }
  const dir = path.dirname(dest)
  const base = path.basename(dest)
  let names: string[] = []
  try {
    names = fs.readdirSync(dir)
  } catch {
    return
  }
  for (const name of names) {
    // 兼容旧版固定 `<dest>.part` 与新版 `<dest>.<sha256>.part`
    if (name === base + '.part' || (name.startsWith(base + '.') && name.endsWith('.part'))) {
      try { fs.rmSync(path.join(dir, name), { force: true }) } catch { /* ignore */ }
    }
  }
}

/** 清理「不属于本次 resumeKey」的历史 part（同名包换 hash 后必须从头下） */
function cleanupStaleParts(dest: string, currentPart: string): void {
  const dir = path.dirname(dest)
  const base = path.basename(dest)
  let names: string[] = []
  try {
    names = fs.readdirSync(dir)
  } catch {
    return
  }
  for (const name of names) {
    if (!(name === base + '.part' || (name.startsWith(base + '.') && name.endsWith('.part')))) continue
    const full = path.join(dir, name)
    if (path.resolve(full) === path.resolve(currentPart)) continue
    try { fs.rmSync(full, { force: true }) } catch { /* 删不掉就让后面的 Range 逻辑兜底 */ }
  }
}

/**
 * 流式下载到文件。
 *
 * 流程：写到 `.part` → 校验大小/sha256 → `rename` 为 `<dest>`。
 * 失败时保留 `.part`（便于下次续传），但**不会**产出 `<dest>`，因此不会被误当成完整包。
 *
 * 续传归属（2026-11-05）：调用方传 `resumeKey=清单 sha256` 时，part 文件名带 hash；
 * 云端 hash 变了就找不到旧 part → 自动从头下载，绝不会拼接两个不同版本的字节。
 */
export async function downloadToFile(url: string, dest: string, opts: DownloadOptions = {}): Promise<DownloadResult> {
  throwIfCancelled(opts.signal)
  const part = downloadPartPath(dest, opts.resumeKey)
  if (opts.resumeKey) cleanupStaleParts(dest, part)
  let start = 0
  if (opts.resume && fs.existsSync(part)) {
    start = fs.statSync(part).size
    // part 已经达到期望大小：先校验 hash，命中就直接落盘（崩溃恢复）；不命中则删掉重下
    if (opts.expectedSize && opts.expectedSize > 0 && start >= opts.expectedSize) {
      if (start === opts.expectedSize && opts.expectedSha256) {
        const sha = await sha256File(part)
        if (sha === opts.expectedSha256.trim().toLowerCase()) {
          if (fs.existsSync(dest)) fs.rmSync(dest, { force: true })
          fs.renameSync(part, dest)
          return { status: 206, size: start, sha256: sha, resumedFrom: start }
        }
      }
      // 大小超了/相等但 hash 不符：这份 part 不可用，从头开始
      fs.rmSync(part, { force: true })
      start = 0
    }
  } else if (fs.existsSync(part)) {
    fs.rmSync(part, { force: true })
  }

  const headers: Record<string, string> = { ...(opts.headers || {}) }
  if (start > 0) headers['Range'] = `bytes=${start}-`

  const res = await requestStream(url, { ...opts, headers })
  if (res.status !== 200 && res.status !== 206) {
    res.stream.destroy()
    throw new HttpStatusError(res.status, `下载失败：服务端返回 HTTP ${res.status}`)
  }

  const contentLength = Number(res.headers['content-length'] || 0)
  const total = opts.expectedSize && opts.expectedSize > 0
    ? opts.expectedSize
    : (contentLength > 0 ? start + contentLength : -1)

  // 服务端不支持 Range 却回了 200 → 必须从头写，否则文件会错位
  let writeStart = start
  let flags: 'a' | 'w' = 'a'
  if (start > 0 && res.status === 200) {
    writeStart = 0
    flags = 'w'
  } else if (start === 0) {
    flags = 'w'
  }

  const hash = crypto.createHash('sha256')
  let received = writeStart
  const hashWhole = opts.computeSha256 !== false && writeStart === 0

  const ws = fs.createWriteStream(part, { flags })
  let lastTick = 0

  try {
    await new Promise<void>((resolve, reject) => {
      res.stream.on('data', (chunk: Buffer) => {
        received += chunk.length
        if (hashWhole) hash.update(chunk)
        const now = Date.now()
        if (opts.onProgress && now - lastTick >= (opts.progressIntervalMs ?? 400)) {
          lastTick = now
          opts.onProgress(received, total)
        }
        if (!ws.write(chunk)) {
          res.stream.pause()
          ws.once('drain', () => res.stream.resume())
        }
      })
      res.stream.on('error', reject)
      res.stream.on('end', () => ws.end())
      ws.on('error', reject)
      ws.on('finish', resolve)
    })
  } catch (err) {
    try { res.stream.destroy() } catch { /* ignore */ }
    try { ws.destroy() } catch { /* ignore */ }
    // 用户取消不是网络故障：统一成可识别类型，并**保留 .part**（下次 Range 续传）
    if (opts.signal?.aborted) throw new DownloadCancelledError()
    throw err
  }

  throwIfCancelled(opts.signal)
  const size = fs.statSync(part).size
  // 大小校验：拿到完整包才继续（服务端中途断开时 size 会小于期望）
  if (opts.expectedSize && opts.expectedSize > 0 && size !== opts.expectedSize) {
    throw new Error(`下载不完整：期望 ${opts.expectedSize} 字节，实际 ${size} 字节（已保留 .part 便于续传）`)
  }

  // 续传场景下 hash 只算了后半段，必须整文件重算
  const sha = opts.computeSha256 === false ? '' : (hashWhole ? hash.digest('hex') : await sha256File(part))

  if (opts.expectedSize && opts.expectedSize > 0 && sha) {
    opts.onProgress?.(size, size)
  }

  if (fs.existsSync(dest)) fs.rmSync(dest, { force: true })
  fs.renameSync(part, dest)

  return { status: res.status, size, sha256: sha, resumedFrom: writeStart }
}

// ============================================================
// 底层：发起请求并返回响应流（不缓冲正文）
// ============================================================

interface StreamResponse {
  status: number
  headers: http.IncomingHttpHeaders
  stream: http.IncomingMessage
}

async function requestStream(url: string, opts: HttpOptions): Promise<StreamResponse> {
  const parsed = new URL(url)
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    throw new Error(`不支持的协议：${parsed.protocol}（仅支持 http/https）`)
  }
  const isHttps = parsed.protocol === 'https:'
  const transport = isHttps ? https : http
  const timeoutMs = opts.timeoutMs ?? 30000

  const requestOptions: https.RequestOptions = {
    method: 'GET',
    hostname: parsed.hostname,
    port: parsed.port || (isHttps ? 443 : 80),
    path: parsed.pathname + parsed.search,
    headers: { 'User-Agent': 'TestSecScan-Updater', ...(opts.headers || {}) },
    // 自签证书放行（升级服务常为自签 TLS；调用方按配置决定是否开启）
    rejectUnauthorized: !opts.ignoreCertErrors,
  }

  // 代理：http/https 代理走 agent（socks 场景由调用方保证不传入）
  if (opts.proxyUrl) {
    requestOptions.agent = await buildProxyAgent(parsed, opts.proxyUrl, !!opts.ignoreCertErrors)
  }

  return await new Promise<StreamResponse>((resolve, reject) => {
    let settled = false
    const req = transport.request(requestOptions, (res) => {
      settled = true
      clearTimeout(timer)
      resolve({ status: res.statusCode || 0, headers: res.headers, stream: res })
    })
    req.on('error', (err) => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      reject(new Error(`请求 ${parsed.host} 失败：${err.message}`))
    })
    // 只对「拿到响应头」设时限；正文可以慢慢传（大包）
    const timer = setTimeout(() => {
      if (settled) return
      settled = true
      try { req.destroy() } catch { /* ignore */ }
      reject(new Error(`请求超时（${timeoutMs}ms）：未能连接 ${parsed.host}:${requestOptions.port}`))
    }, timeoutMs)

    if (opts.signal) {
      if (opts.signal.aborted) {
        try { req.destroy() } catch { /* ignore */ }
        return reject(new Error('请求已取消'))
      }
      opts.signal.addEventListener('abort', () => {
        try { req.destroy() } catch { /* ignore */ }
      }, { once: true })
    }
    req.end()
  })
}

/**
 * 构造代理 agent。
 *
 * **为什么用动态 import 而不是静态具名导入**（不是随手写的）：
 * `http-proxy-agent@5` / `https-proxy-agent@5` 是 CJS 包，Node 原生 ESM 无法取到具名导出
 * （`does not provide an export named 'HttpProxyAgent'`），而本模块要被
 * `node --experimental-strip-types` 直接加载跑单测，所以必须走 `import()`——
 * 它返回 `{ default: module.exports }`，两种运行时都能正确取到构造函数。
 * 打包时会有一条 INEFFECTIVE_DYNAMIC_IMPORT 警告（这两个模块已被 ipcHandlers.ts 静态引入），
 * 属预期，不影响正确性。
 */
async function buildProxyAgent(target: URL, proxyUrl: string, ignoreCertErrors: boolean): Promise<any> {
  if (target.protocol === 'https:') {
    const mod: any = await import('https-proxy-agent')
    const Ctor: any = mod.HttpsProxyAgent || mod.default
    return new Ctor(proxyUrl, { rejectUnauthorized: !ignoreCertErrors })
  }
  const mod: any = await import('http-proxy-agent')
  const Ctor: any = mod.HttpProxyAgent || mod.default
  return new Ctor(proxyUrl)
}
