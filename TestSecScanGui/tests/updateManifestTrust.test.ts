/**
 * updateManifestTrust.test.ts —— 升级清单验签与信任策略（安全地基）
 *
 * 用真实的本地 HTTP 服务端造响应，验证：
 *   - 正常链路能完成 TOFU 固化并通过验签；
 *   - 篡改响应体 / 缺少签名头 / 换公钥 / schema 不匹配 都会被拒绝；
 *   - 304 命中本地缓存时**仍然重新验签**，防止"改本地缓存文件"绕过签名。
 *
 * 为什么值得单独写：sha256 写在清单里，若清单可被篡改则 sha256 校验形同虚设。
 * 这里一旦回归，整个自动升级就是"能装任意包"的状态。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import crypto from 'node:crypto'
import fs from 'node:fs'
import http from 'node:http'
import os from 'node:os'
import path from 'node:path'
import type { AddressInfo } from 'node:net'
import {
  verifyManifestSignature, publicKeyFingerprint, ed25519PublicKeyFromRaw,
  fetchManifest, pickLocalPackage, pickNearMissPackage, parseSignatureHeaders,
  loadTrustedKeys, loadManifestCache, clearManifestCache, buildManifestUrl,
  ManifestTrustError,
} from '../electron/eleMain/update/manifest.ts'
import type { Manifest } from '../electron/eleMain/update/manifest.ts'
import { compareVersions } from '../electron/eleMain/update/semver.ts'

// ---------------------------------------------------------------------------
// 测试夹具：生成 Ed25519 密钥对（导出 32 字节裸公钥，与服务端口径一致）
// ---------------------------------------------------------------------------
function newKeyPair() {
  const { publicKey, privateKey } = crypto.generateKeyPairSync('ed25519')
  const spki = publicKey.export({ format: 'der', type: 'spki' }) as Buffer
  const raw = spki.subarray(spki.length - 32)
  return {
    priv: privateKey,
    pubB64: raw.toString('base64'),
    fingerprint: crypto.createHash('sha256').update(raw).digest('hex').slice(0, 16),
  }
}

function sign(body: Buffer, priv: crypto.KeyObject): string {
  return crypto.sign(null, body, priv).toString('base64')
}

/** 构造一份清单对象 */
function makeManifest(over: Partial<Manifest> = {}): Manifest {
  return {
    schema: 1,
    product: 'TestSecScan',
    channel: 'stable',
    generatedAt: '2026-09-24T12:00:00Z',
    revision: 7,
    components: { gui: { latest: '1.3.0', mandatory: false } },
    packages: [{
      id: 1, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable',
      version: '1.3.0', channel: 'stable',
      fileName: 'TestSecScan-1.3.0-windows-amd64-portable.zip',
      size: 1024, sha256: 'a'.repeat(64),
      url: 'https://example.com/pkg.zip', mandatory: false, releasedAt: '2026-09-24T10:00:00Z',
    }],
    ...over,
  }
}

/** 起一个只服务「清单 + 公钥」两个接口的本地服务端 */
async function startServer(opts: {
  body: Buffer
  /** 用于签名的正文；不传则签 `body`。**与 body 不同即可模拟"响应体被中间人篡改"** */
  signBody?: Buffer
  priv: crypto.KeyObject
  pubB64: string
  fingerprint: string
  keyId?: string
  omitSignature?: boolean
  etag?: string
  onManifest?: () => number
}) {
  let hits = 0
  let lastIfNoneMatch = ''
  const signedBytes = opts.signBody ?? opts.body
  const server = http.createServer((req, res) => {
    const url = req.url || ''
    if (url.startsWith('/api/v1/update/pubkey')) {
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({ alg: 'ed25519', keyId: opts.keyId || 'k1', publicKey: opts.pubB64, fingerprint: opts.fingerprint }))
      return
    }
    if (url.startsWith('/api/v1/update/manifest')) {
      hits++
      lastIfNoneMatch = String(req.headers['if-none-match'] || '')
      const override = opts.onManifest?.()
      const status = override ?? 200
      if (status === 304) {
        res.writeHead(304, { ETag: opts.etag || '' })
        res.end()
        return
      }
      const headers: Record<string, string> = { 'Content-Type': 'application/json' }
      if (!opts.omitSignature) {
        headers['X-TSS-Manifest-Signature'] = sign(signedBytes, opts.priv)
        headers['X-TSS-Manifest-Alg'] = 'ed25519'
        headers['X-TSS-Manifest-Key-Id'] = opts.keyId || 'k1'
        headers['X-TSS-Manifest-Key-Hash'] = opts.fingerprint
      }
      if (opts.etag) headers['ETag'] = opts.etag
      res.writeHead(200, headers)
      res.end(opts.body)
      return
    }
    res.writeHead(404)
    res.end('not found')
  })
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r))
  const port = (server.address() as AddressInfo).port
  return {
    url: `http://127.0.0.1:${port}`,
    hits: () => hits,
    lastIfNoneMatch: () => lastIfNoneMatch,
    close: () => new Promise<void>((r) => server.close(() => r())),
  }
}

function tmpRoot(): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'tss-manifest-'))
}

// ---------------------------------------------------------------------------

test('Ed25519 验签基础：正确签名通过，篡改后失败', () => {
  const kp = newKeyPair()
  const body = Buffer.from(JSON.stringify(makeManifest()))
  const sig = sign(body, kp.priv)
  assert.equal(verifyManifestSignature(body, sig, kp.pubB64), true)
  assert.equal(verifyManifestSignature(Buffer.from(JSON.stringify(makeManifest({ revision: 8 }))), sig, kp.pubB64), false)
  // 另换一把公钥必须失败
  assert.equal(verifyManifestSignature(body, sig, newKeyPair().pubB64), false)
  // 非法 base64 / 空签名不能抛异常，只能返回 false
  assert.equal(verifyManifestSignature(body, '!!!not-base64!!!', kp.pubB64), false)
  assert.equal(verifyManifestSignature(body, '', kp.pubB64), false)
})

test('公钥指纹与裸公钥长度校验', () => {
  const kp = newKeyPair()
  assert.equal(publicKeyFingerprint(kp.pubB64), kp.fingerprint)
  assert.throws(() => ed25519PublicKeyFromRaw(Buffer.alloc(16).toString('base64')), /32 字节/)
})

test('缺少签名头必须报错（不允许"无签名清单"通过）', () => {
  assert.throws(() => parseSignatureHeaders({}), (e: any) => e instanceof ManifestTrustError && e.code === 'no-signature')
  assert.throws(
    () => parseSignatureHeaders({ 'x-tss-manifest-signature': 'abc' }),
    (e: any) => e instanceof ManifestTrustError && e.code === 'no-signature',
  )
})

test('正常链路：TOFU 固化 + 验签通过 + 缓存写入', async () => {
  const kp = newKeyPair()
  const body = Buffer.from(JSON.stringify(makeManifest()))
  const srv = await startServer({ body, priv: kp.priv, pubB64: kp.pubB64, fingerprint: kp.fingerprint, etag: '"7-abc"' })
  const root = tmpRoot()
  try {
    const res = await fetchManifest({ root, serverUrl: srv.url, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable' })
    assert.equal(res.firstTrust, true, '首次应完成 TOFU 固化')
    assert.equal(res.manifest.revision, 7)
    assert.equal(res.etag, '"7-abc"')

    const trusted = loadTrustedKeys(root)
    assert.ok(trusted.current, '信任表应写入固化公钥')
    assert.equal(trusted.current!.keyHash, kp.fingerprint)

    const cache = loadManifestCache(root)
    assert.ok(cache, '应写入清单缓存')
    assert.equal(Buffer.from(cache!.bodyB64, 'base64').toString('utf-8'), body.toString('utf-8'))
  } finally {
    await srv.close()
  }
})

test('篡改响应体 → 验签失败并拒绝', async () => {
  const kp = newKeyPair()
  const good = Buffer.from(JSON.stringify(makeManifest()))
  // 服务端签名的是 good，实际返回被篡改的 body（模拟中间人改内容）
  const tampered = Buffer.from(JSON.stringify(makeManifest({ revision: 99 })))
  const srv = await startServer({ body: tampered, signBody: good, priv: kp.priv, pubB64: kp.pubB64, fingerprint: kp.fingerprint })
  const root = tmpRoot()
  try {
    await assert.rejects(
      () => fetchManifest({ root, serverUrl: srv.url }),
      (e: any) => e instanceof ManifestTrustError && e.code === 'bad-signature',
    )
  } finally {
    await srv.close()
  }
})

test('缺少签名头 → 直接拒绝，不写缓存', async () => {
  const kp = newKeyPair()
  const body = Buffer.from(JSON.stringify(makeManifest()))
  const srv = await startServer({ body, priv: kp.priv, pubB64: kp.pubB64, fingerprint: kp.fingerprint, omitSignature: true, etag: '"7-abc"' })
  const root = tmpRoot()
  try {
    await assert.rejects(
      () => fetchManifest({ root, serverUrl: srv.url }),
      (e: any) => e instanceof ManifestTrustError && e.code === 'no-signature',
    )
    assert.equal(loadManifestCache(root), null, '未验签不得写缓存')
  } finally {
    await srv.close()
  }
})

test('换公钥 → 拒绝升级（防换钥攻击）', async () => {
  const first = newKeyPair()
  const body = Buffer.from(JSON.stringify(makeManifest()))
  const srv1 = await startServer({ body, priv: first.priv, pubB64: first.pubB64, fingerprint: first.fingerprint })
  const root = tmpRoot()
  try {
    await fetchManifest({ root, serverUrl: srv1.url })
  } finally {
    await srv1.close()
  }

  // 换成另一把密钥再服务同样接口
  const attacker = newKeyPair()
  const srv2 = await startServer({ body, priv: attacker.priv, pubB64: attacker.pubB64, fingerprint: attacker.fingerprint })
  try {
    await assert.rejects(
      () => fetchManifest({ root, serverUrl: srv2.url }),
      (e: any) => e instanceof ManifestTrustError && e.code === 'key-changed',
    )
  } finally {
    await srv2.close()
  }
})

test('公钥接口与响应头指纹不一致 → 拒绝', async () => {
  const kp = newKeyPair()
  const other = newKeyPair()
  const body = Buffer.from(JSON.stringify(makeManifest()))
  // 响应头声明 kp 的指纹，但 /pubkey 返回 other 的公钥
  const srv = await startServer({ body, priv: kp.priv, pubB64: other.pubB64, fingerprint: kp.fingerprint })
  const root = tmpRoot()
  try {
    await assert.rejects(
      () => fetchManifest({ root, serverUrl: srv.url }),
      (e: any) => e instanceof ManifestTrustError && e.code === 'pubkey-mismatch',
    )
  } finally {
    await srv.close()
  }
})

test('304 命中缓存：复用但仍重新验签，且不带 If-None-Match 时不会 304', async () => {
  const kp = newKeyPair()
  const body = Buffer.from(JSON.stringify(makeManifest()))
  const srv = await startServer({
    body, priv: kp.priv, pubB64: kp.pubB64, fingerprint: kp.fingerprint, etag: '"7-abc"',
    onManifest: () => 304,
  })
  const root = tmpRoot()
  try {
    // 第一次：缓存为空 → 请求头不带 If-None-Match，但服务端仍回 304 → 应报错提示重试
    await assert.rejects(() => fetchManifest({ root, serverUrl: srv.url }), /本地没有清单缓存/)

    // 预置一份合法缓存（用同样的密钥签名）
    const meta = { alg: 'ed25519', keyId: 'k1', keyHash: kp.fingerprint, value: sign(body, kp.priv) }
    fs.mkdirSync(path.join(root, 'GuiConfig', 'update'), { recursive: true })
    fs.writeFileSync(
      path.join(root, 'GuiConfig', 'update', 'manifest-cache.json'),
      JSON.stringify({ etag: '"7-abc"', bodyB64: body.toString('base64'), meta, fetchedAt: new Date().toISOString() }),
    )
    // 先固化信任
    loadTrustedKeys(root)
    fs.writeFileSync(
      path.join(root, 'GuiConfig', 'update', 'trusted-keys.json'),
      JSON.stringify({ version: 1, current: { keyB64: kp.pubB64, keyHash: kp.fingerprint, keyId: 'k1', trustedAt: new Date().toISOString() }, history: [] }),
    )

    const res = await fetchManifest({ root, serverUrl: srv.url })
    assert.equal(res.notModified, true)
    assert.equal(res.manifest.revision, 7)
    assert.equal(srv.lastIfNoneMatch(), '"7-abc"', '应带上 If-None-Match')
  } finally {
    await srv.close()
  }
})

test('缓存被篡改：304 复用前重新验签，失败则清缓存并拒绝', async () => {
  const kp = newKeyPair()
  const body = Buffer.from(JSON.stringify(makeManifest()))
  const srv = await startServer({
    body, priv: kp.priv, pubB64: kp.pubB64, fingerprint: kp.fingerprint, etag: '"7-abc"',
    onManifest: () => 304,
  })
  const root = tmpRoot()
  try {
    const dir = path.join(root, 'GuiConfig', 'update')
    fs.mkdirSync(dir, { recursive: true })
    fs.writeFileSync(path.join(dir, 'trusted-keys.json'), JSON.stringify({
      version: 1, current: { keyB64: kp.pubB64, keyHash: kp.fingerprint, keyId: 'k1', trustedAt: new Date().toISOString() }, history: [],
    }))
    // 篡改缓存内容（签名仍对应原始 body）
    const evil = Buffer.from(JSON.stringify(makeManifest({ revision: 42 })))
    fs.writeFileSync(path.join(dir, 'manifest-cache.json'), JSON.stringify({
      etag: '"7-abc"', bodyB64: evil.toString('base64'),
      meta: { alg: 'ed25519', keyId: 'k1', keyHash: kp.fingerprint, value: sign(body, kp.priv) },
      fetchedAt: new Date().toISOString(),
    }))

    await assert.rejects(
      () => fetchManifest({ root, serverUrl: srv.url }),
      (e: any) => e instanceof ManifestTrustError && e.code === 'bad-signature',
    )
    assert.equal(loadManifestCache(root), null, '验签失败的缓存必须被清除')

    // 清除缓存后再次拉取：不再带 If-None-Match，服务端仍 304 → 提示重试
    await assert.rejects(() => fetchManifest({ root, serverUrl: srv.url }), /本地没有清单缓存/)
  } finally {
    await srv.close()
  }
})

test('不支持的 schema 必须拒绝', async () => {
  const kp = newKeyPair()
  const body = Buffer.from(JSON.stringify(makeManifest({ schema: 2 } as any)))
  const srv = await startServer({ body, priv: kp.priv, pubB64: kp.pubB64, fingerprint: kp.fingerprint })
  const root = tmpRoot()
  try {
    await assert.rejects(() => fetchManifest({ root, serverUrl: srv.url }), /不支持的清单结构版本/)
  } finally {
    await srv.close()
  }
})

test('pickLocalPackage 必须四维全等，不能"退而求其次"', () => {
  const m = makeManifest({
    packages: [
      { ...makeManifest().packages[0], id: 1, os: 'windows', form: 'installer' },
      { ...makeManifest().packages[0], id: 2, os: 'linux', form: 'portable' },
      { ...makeManifest().packages[0], id: 3, os: 'windows', form: 'portable', arch: 'amd64' },
    ],
  })
  const hit = pickLocalPackage(m, { component: 'gui', os: 'windows', arch: 'amd64', form: 'portable' })
  assert.equal(hit?.id, 3)

  // 架构不匹配时宁可不升级，也不能拿 x64 包装到 arm 上
  assert.equal(pickLocalPackage(m, { component: 'gui', os: 'windows', arch: 'arm64', form: 'portable' }), null)
  assert.equal(pickLocalPackage(m, { component: 'controller', os: 'windows', arch: 'amd64', form: 'portable' }), null)
  assert.equal(pickLocalPackage({ ...m, packages: [] }, { component: 'gui', os: 'windows', arch: 'amd64', form: 'portable' }), null)
})

test('pickNearMissPackage：近失配诊断（同平台其它形态的最高版本，实测 setup.exe 标成 portable）', () => {
  const m = makeManifest({
    packages: [
      { ...makeManifest().packages[0], id: 1, form: 'portable', version: '1.4.3' },
      { ...makeManifest().packages[0], id: 2, form: 'installer', version: '1.4.6', fileName: 'TestSecScan-1.4.6-x64-setup.exe' },
      { ...makeManifest().packages[0], id: 3, os: 'linux', form: 'portable', version: '1.4.9' },
      { ...makeManifest().packages[0], id: 4, component: 'controller', version: '1.5.0' },
    ],
  })
  // 本机 installer 不存在 → 近失配取同平台（windows/amd64）其它形态里版本最高的 installer 1.4.6
  const near = pickNearMissPackage(m, { component: 'gui', os: 'windows', arch: 'amd64' })
  assert.equal(near?.version, '1.4.6')
  assert.equal(near?.form, 'installer')

  // 平台对不上 → 没有近失配（linux 的 1.4.9 和 controller 的 1.5.0 都不能算）
  assert.equal(pickNearMissPackage(m, { component: 'gui', os: 'windows', arch: 'arm64' }), null)
  assert.equal(pickNearMissPackage({ ...m, packages: [] }, { component: 'gui', os: 'windows', arch: 'amd64' }), null)
})

test('shouldUpdate 语义：清单版本更高才升级（由 semver 比较驱动）', () => {
  const need = (remote: string, local: string) => {
    const c = compareVersions(remote, local)
    return c === null ? null : c > 0
  }
  assert.equal(need('1.3.0', '1.0.0'), true)
  assert.equal(need('1.0.0', '1.3.0'), false)
  assert.equal(need('1.3.0-rc.1', '1.3.0'), false)
  assert.equal(need('1.3.0', 'bad'), null)
})

test('buildManifestUrl 拼接与去尾斜杠', () => {
  assert.equal(
    buildManifestUrl({ serverUrl: 'https://a.b:9443/', component: 'gui', os: 'windows', arch: 'amd64', form: 'portable', channel: 'stable' }),
    'https://a.b:9443/api/v1/update/manifest?channel=stable&component=gui&os=windows&arch=amd64&form=portable',
  )
  assert.equal(buildManifestUrl({ serverUrl: 'https://a.b' }), 'https://a.b/api/v1/update/manifest')
  assert.throws(() => buildManifestUrl({ serverUrl: '' }), /未配置升级服务地址/)
})

test('clearManifestCache 幂等（不存在的缓存不报错）', () => {
  const root = tmpRoot()
  clearManifestCache(root)
  clearManifestCache(root)
  assert.equal(loadManifestCache(root), null)
})
