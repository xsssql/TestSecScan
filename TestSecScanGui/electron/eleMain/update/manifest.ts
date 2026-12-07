/**
 * eleMain/update/manifest.ts —— 升级清单的获取、验签与缓存
 *
 * ## 为什么清单必须验签（这是整套升级的安全地基）
 * `sha256` 写在清单里。若清单本身可被中间人篡改，攻击者把 `url` 指向恶意包、同时改掉 `sha256`，
 * 客户端校验必然通过 —— **sha256 校验形同虚设**。所以清单必须带签名，且客户端必须验签。
 *
 * ## 签名为什么在响应头而不是 JSON 体内
 * 服务端把签名放在响应头（`X-TSS-Manifest-Signature`），签名对象是**响应体的原始字节**。
 * 这样客户端按收到的字节直接验签即可，不必在 Go / TypeScript 两侧复刻 JSON 序列化细节
 * （字段顺序、HTML 转义、数字精度、omitempty 差异）—— 少掉一整类跨端不一致风险。
 *
 * ## 信任策略：TOFU（Trust On First Use）+ 换钥即拒
 * - 首次取到公钥后固化到 `<root>/GuiConfig/update/trusted-keys.json`；
 * - 之后每次验签都用**固化下来的公钥**，而不是当次响应里带的公钥（否则攻击者连公钥一起换即可）；
 * - 公钥指纹变化 → **拒绝升级并告警**，要求人工确认（防"换钥"攻击）。
 *
 * ## 缓存
 * 命中 `If-None-Match` 返回 304 时复用本地缓存，但**复用前仍然重新验签** ——
 * 否则"篡改本地缓存文件"就成了绕过签名的捷径。
 */

import fs from 'fs'
import path from 'path'
import crypto from 'crypto'
import { fetchJson } from './httpClient'
// 类型必须单独用 `import type`：`--experimental-strip-types` 不做类型推断，
// 混在值导入里会在运行时找同名的导出而报 "does not provide an export named …"。
import type { HttpOptions } from './httpClient'

// ============================================================
// 类型（与 TestSecVulnService 的 model.Manifest* 一一对应）
// ============================================================

/** 清单内的单个包体条目 */
export interface ManifestPackage {
  id: number
  component: string
  os: string
  arch: string
  form: string
  version: string
  channel: string
  fileName: string
  size: number
  sha256: string
  url: string
  urls?: string[]
  mandatory: boolean
  minFromVersion?: string
  releasedAt: string
  notes?: string
  notesUrl?: string
  /**
   * 2026-11-05：该包由控制器缓存/分发（GUI 不直连升级服务）。
   * 下载时必须走 controllerTransport 的分片接口，而不是 pkg.url。
   */
  viaController?: boolean
}

/** 单个组件的目标版本 */
export interface ManifestComponent {
  latest: string
  mandatory: boolean
}

/** 升级清单 */
export interface Manifest {
  schema: number
  product: string
  channel: string
  generatedAt: string
  revision: number
  components: Record<string, ManifestComponent>
  packages: ManifestPackage[]
}

/** 清单签名元信息（来自响应头或 /pubkey 接口） */
export interface SignatureMeta {
  alg: string
  keyId: string
  keyHash: string
  value: string
  /** 仅 /pubkey 接口会给出公钥本体 */
  keyB64?: string
}

/** 拉取结果 */
export interface ManifestFetchResult {
  /** 304 命中本地缓存 */
  notModified: boolean
  manifest: Manifest
  meta: SignatureMeta
  etag: string
  /** 本次是否完成了 TOFU 首次固化 */
  firstTrust: boolean
}

/** 拉取参数 */
export interface ManifestFetchOptions extends HttpOptions {
  /** 安装根目录（用于读写信任表与缓存） */
  root: string
  /** 清单接口基址，如 https://scan.example.com:9443 */
  serverUrl: string
  channel?: string
  component?: string
  os?: string
  arch?: string
  form?: string
}

/** 签名/信任相关错误 */
export class ManifestTrustError extends Error {
  code: 'key-changed' | 'bad-signature' | 'no-signature' | 'pubkey-mismatch' | 'untrusted'
  constructor(code: ManifestTrustError['code'], message: string) {
    super(message)
    this.name = 'ManifestTrustError'
    this.code = code
  }
}

/** 信任表与缓存路径 */
export const UPDATE_DIR_REL = path.join('GuiConfig', 'update')
const TRUSTED_KEYS_FILE = 'trusted-keys.json'
const MANIFEST_CACHE_FILE = 'manifest-cache.json'

// ============================================================
// Ed25519 公钥与验签
// ============================================================

/** SPKI DER 前缀（Ed25519）：302a300506032b6570032100 + 32 字节裸公钥 */
const ED25519_SPKI_PREFIX = Buffer.from('302a300506032b6570032100', 'hex')

/** 由 base64 裸公钥构造 Node KeyObject */
export function ed25519PublicKeyFromRaw(pubB64: string): crypto.KeyObject {
  const raw = Buffer.from(String(pubB64 || '').trim(), 'base64')
  if (raw.length !== 32) {
    throw new ManifestTrustError('untrusted', `Ed25519 公钥长度应为 32 字节，实际 ${raw.length}`)
  }
  return crypto.createPublicKey({
    key: Buffer.concat([ED25519_SPKI_PREFIX, raw]),
    format: 'der',
    type: 'spki',
  })
}

/** 公钥指纹：SHA-256 前 16 位十六进制（与服务端 upgrade.PublicKeyHash 同口径） */
export function publicKeyFingerprint(pubB64: string): string {
  const raw = Buffer.from(String(pubB64 || '').trim(), 'base64')
  return crypto.createHash('sha256').update(raw).digest('hex').slice(0, 16)
}

/**
 * 校验清单响应体签名。
 * @param body 响应体的**原始字节**（务必是未重新序列化的 Buffer）
 * @param sigB64 base64 签名（标准编码）
 * @param pubB64 base64 公钥（32 字节裸值）
 */
export function verifyManifestSignature(body: Buffer, sigB64: string, pubB64: string): boolean {
  try {
    const sig = Buffer.from(String(sigB64 || '').trim(), 'base64')
    if (!sig.length) return false
    const key = ed25519PublicKeyFromRaw(pubB64)
    // Ed25519 的算法参数必须为 null
    return crypto.verify(null, body, key, sig)
  } catch {
    return false
  }
}

// ============================================================
// 信任表（TOFU）
// ============================================================

interface TrustedKeyEntry {
  keyB64: string
  keyHash: string
  keyId: string
  trustedAt: string
}

interface TrustedKeysFile {
  version: 1
  current: TrustedKeyEntry | null
  history?: TrustedKeyEntry[]
}

/** 读取信任表；文件缺失或损坏时返回空表（不抛异常，交由调用方决定是否 TOFU） */
export function loadTrustedKeys(root: string): TrustedKeysFile {
  try {
    const raw = fs.readFileSync(path.join(root, UPDATE_DIR_REL, TRUSTED_KEYS_FILE), 'utf-8')
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed === 'object') return parsed as TrustedKeysFile
  } catch { /* 不存在/损坏都按"尚未信任"处理 */ }
  return { version: 1, current: null, history: [] }
}

/** 写入信任表（首次固化或人工确认后更新） */
export function saveTrustedKeys(root: string, file: TrustedKeysFile): void {
  const dir = path.join(root, UPDATE_DIR_REL)
  fs.mkdirSync(dir, { recursive: true })
  const target = path.join(dir, TRUSTED_KEYS_FILE)
  const tmp = target + '.tmp'
  fs.writeFileSync(tmp, JSON.stringify(file, null, 2), 'utf-8')
  fs.renameSync(tmp, target)
}

/**
 * 判定当前响应中的公钥是否可信，必要时完成 TOFU 固化。
 *
 * @param root 安装根
 * @param meta 响应头里的签名元信息（含 keyHash / keyId）
 * @param fetchedPubKeyB64 从 /pubkey 接口取到的公钥（仅当本地无信任记录或指纹不符时才去取）
 */
export function evaluateTrust(
  root: string,
  meta: { keyId: string; keyHash: string },
  fetchedPubKeyB64?: string,
): { ok: boolean; key: TrustedKeyEntry; firstTrust: boolean } {
  const file = loadTrustedKeys(root)
  const current = file.current

  if (current) {
    // 已信任过：本次响应的 keyHash 必须与固化值一致；不一致即拒（防换钥）
    if (current.keyHash !== meta.keyHash) {
      throw new ManifestTrustError(
        'key-changed',
        `清单签名公钥发生变化（已信任 ${current.keyHash}，本次 ${meta.keyHash}）。` +
        '可能是服务端更换了签名密钥；出于安全考虑已拒绝本次升级，请人工确认后在本机信任表中更新。',
      )
    }
    return { ok: true, key: current, firstTrust: false }
  }

  // 首次使用：TOFU 固化
  if (!fetchedPubKeyB64) {
    throw new ManifestTrustError('untrusted', '本地尚无信任的签名公钥，且未能取到公钥')
  }
  const fp = publicKeyFingerprint(fetchedPubKeyB64)
  if (fp !== meta.keyHash) {
    throw new ManifestTrustError(
      'pubkey-mismatch',
      `公钥指纹与清单响应头不一致（/pubkey 得到 ${fp}，响应头声明 ${meta.keyHash}）`,
    )
  }
  const entry: TrustedKeyEntry = {
    keyB64: fetchedPubKeyB64,
    keyHash: fp,
    keyId: meta.keyId,
    trustedAt: new Date().toISOString(),
  }
  saveTrustedKeys(root, { version: 1, current: entry, history: file.history || [] })
  return { ok: true, key: entry, firstTrust: true }
}

// ============================================================
// 清单缓存（配合 ETag / 304）
// ============================================================

interface ManifestCache {
  etag: string
  /** 响应体 base64（必须保留原始字节，重新序列化会破坏签名） */
  bodyB64: string
  meta: SignatureMeta
  fetchedAt: string
}

function cachePath(root: string): string {
  return path.join(root, UPDATE_DIR_REL, MANIFEST_CACHE_FILE)
}

export function loadManifestCache(root: string): ManifestCache | null {
  try {
    const raw = fs.readFileSync(cachePath(root), 'utf-8')
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed.bodyB64 === 'string' && parsed.bodyB64) return parsed as ManifestCache
  } catch { /* ignore */ }
  return null
}

export function saveManifestCache(root: string, cache: ManifestCache): void {
  const dir = path.join(root, UPDATE_DIR_REL)
  fs.mkdirSync(dir, { recursive: true })
  const target = cachePath(root)
  const tmp = target + '.tmp'
  fs.writeFileSync(tmp, JSON.stringify(cache), 'utf-8')
  fs.renameSync(tmp, target)
}

export function clearManifestCache(root: string): void {
  try { fs.rmSync(cachePath(root), { force: true }) } catch { /* ignore */ }
}

// ============================================================
// 主流程
// ============================================================

/** 把响应头里的签名元信息解析出来（缺失即报错，不允许"无签名清单"通过） */
export function parseSignatureHeaders(headers: Record<string, any>): SignatureMeta {
  const get = (k: string) => {
    const v = headers[k] ?? headers[k.toLowerCase()]
    return Array.isArray(v) ? String(v[0]) : v === undefined ? '' : String(v)
  }
  const meta: SignatureMeta = {
    alg: get('x-tss-manifest-alg'),
    keyId: get('x-tss-manifest-key-id'),
    keyHash: get('x-tss-manifest-key-hash'),
    value: get('x-tss-manifest-signature'),
  }
  if (!meta.value) {
    throw new ManifestTrustError('no-signature', '升级清单响应缺少签名头（X-TSS-Manifest-Signature）')
  }
  if (!meta.keyHash) {
    throw new ManifestTrustError('no-signature', '升级清单响应缺少公钥指纹头（X-TSS-Manifest-Key-Hash）')
  }
  return meta
}

/** 由基址与参数拼出清单接口 URL */
export function buildManifestUrl(opts: Pick<ManifestFetchOptions, 'serverUrl' | 'channel' | 'component' | 'os' | 'arch' | 'form'>): string {
  const base = String(opts.serverUrl || '').trim().replace(/\/+$/, '')
  if (!base) throw new Error('未配置升级服务地址')
  const q = new URLSearchParams()
  if (opts.channel) q.set('channel', opts.channel)
  if (opts.component) q.set('component', opts.component)
  if (opts.os) q.set('os', opts.os)
  if (opts.arch) q.set('arch', opts.arch)
  if (opts.form) q.set('form', opts.form)
  const suffix = q.toString()
  return `${base}/api/v1/update/manifest${suffix ? '?' + suffix : ''}`
}

/** 由基址拼出公钥接口 URL */
export function buildPubkeyUrl(serverUrl: string): string {
  const base = String(serverUrl || '').trim().replace(/\/+$/, '')
  return `${base}/api/v1/update/pubkey`
}

/**
 * 拉取并验证升级清单。
 *
 * 顺序（每一步失败都直接抛出，不降级）：
 *   1. 带 If-None-Match 请求清单；
 *   2. 304 → 复用本地缓存，但仍然验签后再返回；
 *   3. 200 → 解析签名头 → 取/校验信任公钥 → 验签 → 解 JSON → 写缓存。
 */
export async function fetchManifest(opts: ManifestFetchOptions): Promise<ManifestFetchResult> {
  const url = buildManifestUrl(opts)
  const cache = loadManifestCache(opts.root)
  const headers: Record<string, string> = { ...(opts.headers || {}) }
  if (cache?.etag) headers['If-None-Match'] = cache.etag

  const res = await fetchJson(url, { ...opts, headers })

  // ── 304：复用缓存（**仍然验签**，防止本地缓存被篡改） ──
  if (res.status === 304) {
    if (!cache) throw new Error('服务端返回 304 但本地没有清单缓存（请重试）')
    const body = Buffer.from(cache.bodyB64, 'base64')
    const trust = evaluateTrust(opts.root, cache.meta)
    if (!verifyManifestSignature(body, cache.meta.value, trust.key.keyB64)) {
      clearManifestCache(opts.root)
      throw new ManifestTrustError('bad-signature', '本地缓存的清单验签失败（缓存可能被篡改），已清除缓存，请重试')
    }
    return {
      notModified: true,
      manifest: JSON.parse(body.toString('utf-8')) as Manifest,
      meta: cache.meta,
      etag: cache.etag,
      firstTrust: trust.firstTrust,
    }
  }

  if (res.status !== 200) {
    throw new Error(`获取升级清单失败：HTTP ${res.status}`)
  }

  // ── 200：验签 ──
  const meta = parseSignatureHeaders(res.headers as Record<string, any>)
  let trust = (() => {
    try {
      return evaluateTrust(opts.root, meta)
    } catch (err) {
      // 本地无信任记录（首次使用）时才去取公钥；换钥等其他错误直接上抛
      if (err instanceof ManifestTrustError && err.code === 'untrusted') return null
      throw err
    }
  })()

  if (!trust) {
    const pubRes = await fetchJson(buildPubkeyUrl(opts.serverUrl), { ...opts })
    if (pubRes.status !== 200) {
      throw new ManifestTrustError('untrusted', `获取签名公钥失败：HTTP ${pubRes.status}`)
    }
    const pubJson = JSON.parse(pubRes.body.toString('utf-8'))
    trust = evaluateTrust(opts.root, meta, String(pubJson.publicKey || ''))
  }

  if (!verifyManifestSignature(res.body, meta.value, trust.key.keyB64)) {
    throw new ManifestTrustError('bad-signature', '升级清单验签失败：内容可能被篡改，已拒绝本次升级')
  }

  let manifest: Manifest
  try {
    manifest = JSON.parse(res.body.toString('utf-8')) as Manifest
  } catch (e: any) {
    throw new Error(`升级清单不是合法 JSON：${e.message}`)
  }
  if (manifest.schema !== 1) {
    throw new Error(`不支持的清单结构版本 schema=${manifest.schema}（本客户端支持 1，请先升级客户端）`)
  }

  const etag = String((res.headers as any).etag || '').replace(/^W\//, '')
  if (etag) {
    saveManifestCache(opts.root, {
      etag,
      bodyB64: res.body.toString('base64'),
      meta,
      fetchedAt: new Date().toISOString(),
    })
  }

  return { notModified: false, manifest, meta, etag, firstTrust: trust.firstTrust }
}

/**
 * 从清单里挑出「本机该用哪个包体」。
 *
 * 判定维度必须**完全一致**：component + os + arch + form。
 * 任一维度对不上都视为"没有适用于本机的包"，而不是退而求其次拿别的（拿错包会装坏程序）。
 */
export function pickLocalPackage(
  manifest: Manifest,
  self: { component: string; os: string; arch: string; form: string },
): ManifestPackage | null {
  if (!manifest?.packages?.length) return null
  return manifest.packages.find(
    (p) => p.component === self.component && p.os === self.os && p.arch === self.arch && p.form === self.form,
  ) || null
}

/**
 * 四元组严格匹配失败时的「近失配」诊断（2026-11-14）：
 * 找同 component + os + arch、任意形态里**版本最高**的包，用于区分
 * 「云端有新版但形态标错/不匹配」（实测报障：setup.exe 标成 portable）与
 * 「云端根本没发布本机平台（os/arch）的包」。此函数只做诊断展示，
 * 绝不能把它的结果当升级包使用（形态不同装上去会坏）。
 */
export function pickNearMissPackage(
  manifest: Manifest,
  self: { component: string; os: string; arch: string },
): ManifestPackage | null {
  if (!manifest?.packages?.length) return null
  let best: ManifestPackage | null = null
  for (const p of manifest.packages) {
    if (p.component !== self.component || p.os !== self.os || p.arch !== self.arch) continue
    if (!best || cmpVersionSegments(p.version, best.version) > 0) best = p
  }
  return best
}

/** 逐段数值比较（仅用于近失配挑最高版本；非法段按字符串比较兜底） */
function cmpVersionSegments(a: string, b: string): number {
  const pa = String(a || '').split(/[.\-+]/)
  const pb = String(b || '').split(/[.\-+]/)
  const n = Math.max(pa.length, pb.length)
  for (let i = 0; i < n; i++) {
    const sa = pa[i] ?? '0'
    const sb = pb[i] ?? '0'
    const na = Number(sa)
    const nb = Number(sb)
    if (Number.isFinite(na) && Number.isFinite(nb) && na !== nb) return na - nb
    if (sa !== sb) return sa < sb ? -1 : 1
  }
  return 0
}

/**
 * 判断是否需要升级。
 * 返回 null 表示版本号不可解析（不得据此提示升级）。
 */
export function shouldUpdate(remoteVersion: string, localVersion: string, compare: (a: string, b: string) => number | null): boolean | null {
  const c = compare(remoteVersion, localVersion)
  if (c === null) return null
  return c > 0
}
