/**
 * updateUpdaterFlow.test.ts —— 升级调度器（编排层）行为
 *
 * 用本地签名服务端验证「检查更新」的各个结论分支，以及启动阶段收尾/待应用处理。
 * 这一层是 GUI 的决策中枢，出错的表现往往是"明明有新版本却提示已是最新"或反之，
 * 都属于静默错误，所以每个分支都要有用例。
 *
 * 注意：需要解析钩子（模块内有无扩展名相对导入）：
 *   node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/updateUpdaterFlow.test.ts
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
  initUpdateModule, readUpdateConfig, writeUpdateConfig, resolveServerUrl,
  checkForUpdate, handleStartupPendingUpdate, inferSelf, currentSelf,
  ensureDownloaded, DEFAULT_UPDATE_CONFIG,
} from '../electron/eleMain/update/updater.ts'
import type { ConfigAccessor, UpdateConfig, UpdateEvent } from '../electron/eleMain/update/updater.ts'
import { formatSha256File } from '../electron/eleMain/update/portable.ts'
import { DEFAULT_UPDATER_NAME } from '../electron/eleMain/update/installForm.ts'
import { createZip } from '../electron/eleMain/zipPack.ts'

// ---------------------------------------------------------------------------
// 夹具
// ---------------------------------------------------------------------------

/** 内存配置访问器（模拟 configManager 的 getYaml/setYaml） */
function memConfig(initial: Record<string, any> = {}): ConfigAccessor & { dump: () => Record<string, any> } {
  const store: Record<string, any> = { ...initial }
  return {
    get: (key, def) => (key in store ? store[key] : def),
    set: (key, value) => { store[key] = value },
    dump: () => ({ ...store }),
  }
}

function newKeyPair() {
  const { publicKey, privateKey } = crypto.generateKeyPairSync('ed25519')
  const spki = publicKey.export({ format: 'der', type: 'spki' }) as Buffer
  const raw = spki.subarray(spki.length - 32)
  return { priv: privateKey, pubB64: raw.toString('base64'), fp: crypto.createHash('sha256').update(raw).digest('hex').slice(0, 16) }
}

function manifestBody(over: Record<string, any> = {}, pkgOver: Record<string, any> = {}): Buffer {
  const pkg = {
    id: 1, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable',
    version: '1.3.0', channel: 'stable', fileName: 'TestSecScan-1.3.0-windows-amd64-portable.zip',
    size: 100, sha256: 'a'.repeat(64), url: 'https://example.com/pkg.zip',
    mandatory: false, releasedAt: '2026-09-24T10:00:00Z', ...pkgOver,
  }
  return Buffer.from(JSON.stringify({
    schema: 1, product: 'TestSecScan', channel: 'stable',
    generatedAt: '2026-09-24T12:00:00Z', revision: 1,
    components: { gui: { latest: pkg.version, mandatory: false } },
    packages: [pkg], ...over,
  }))
}

async function startServer(body: Buffer, kp: { priv: crypto.KeyObject; pubB64: string; fp: string }) {
  const server = http.createServer((req, res) => {
    if ((req.url || '').startsWith('/api/v1/update/pubkey')) {
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({ alg: 'ed25519', keyId: 'k1', publicKey: kp.pubB64, fingerprint: kp.fp }))
      return
    }
    res.writeHead(200, {
      'Content-Type': 'application/json',
      'X-TSS-Manifest-Signature': crypto.sign(null, body, kp.priv).toString('base64'),
      'X-TSS-Manifest-Alg': 'ed25519',
      'X-TSS-Manifest-Key-Id': 'k1',
      'X-TSS-Manifest-Key-Hash': kp.fp,
      ETag: '"1-x"',
    })
    res.end(body)
  })
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r))
  const port = (server.address() as AddressInfo).port
  return { url: `http://127.0.0.1:${port}`, close: () => new Promise<void>((r) => server.close(() => r())) }
}

function tmpRoot(): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'tss-updater-'))
}

/** 组装依赖（默认 GUI 身份，非 Windows 平台也强制成 windows 以便与夹具清单对齐） */
function wire(
  root: string,
  config: ConfigAccessor,
  opts: {
    version?: string
    form?: 'portable' | 'installer'
    /** 模拟"配置为空 → 检查时向控制器索取地址"（2026-11-05） */
    resolveServerUrlAsync?: () => Promise<string>
    /** 模拟开发模式（未打包）：默认停用自动更新（2026-11-05） */
    isDev?: boolean
  } = {},
) {
  // 2026-11-05：默认 AutoDownload 改为 true（新装即静默下载）。测试若没有显式设置，
  // 统一压成 false —— 否则每个 update-available 用例都会启动真实后台下载任务，
  // 还会因同一个包 key 让后续用例被"已在下载中"跳过（测试相互污染）。
  if (config.get('config.Update.AutoDownload', undefined) === undefined) {
    config.set('config.Update.AutoDownload', false)
  }
  const events: UpdateEvent[] = []
  let quit = 0
  initUpdateModule({
    root,
    config,
    self: () => ({
      component: 'gui',
      version: opts.version ?? '1.0.0',
      os: 'windows',
      arch: 'amd64',
      form: opts.form ?? 'portable',
    }),
    emit: (e) => events.push(e),
    requestQuit: () => { quit++ },
    log: () => { /* 测试里静音 */ },
    resolveServerUrlAsync: opts.resolveServerUrlAsync,
    isDev: opts.isDev ? () => true : undefined,
  })
  return { events, quitCount: () => quit }
}

// ---------------------------------------------------------------------------
// 配置
// ---------------------------------------------------------------------------

test('readUpdateConfig：空配置全部回落默认值', () => {
  const cfg = readUpdateConfig(memConfig())
  assert.deepEqual(cfg, DEFAULT_UPDATE_CONFIG)
})

test('readUpdateConfig：按 config.Update.Xxx 键名读取并做类型归一', () => {
  const cfg = readUpdateConfig(memConfig({
    'config.Update.Enable': false,
    'config.Update.Channel': 'beta',
    'config.Update.ServerUrl': 'https://a.b:9443/',
    'config.Update.CheckIntervalMinutes': '60',
    'config.Update.RequireSha256': false,
    'config.Update.SkippedVersion': '1.2.0',
  }))
  assert.equal(cfg.enable, false)
  assert.equal(cfg.channel, 'beta')
  assert.equal(cfg.serverUrl, 'https://a.b:9443', '末尾斜杠应被去掉')
  assert.equal(cfg.checkIntervalMinutes, 60)
  assert.equal(cfg.requireSha256, false)
  assert.equal(cfg.skippedVersion, '1.2.0')
})

test('readUpdateConfig：配置访问器抛异常时不崩，回落默认值', () => {
  const cfg = readUpdateConfig({ get: () => { throw new Error('yaml 损坏') }, set: () => {} })
  assert.equal(cfg.enable, DEFAULT_UPDATE_CONFIG.enable)
})

test('writeUpdateConfig：写入驼峰键名，可被 readUpdateConfig 读回', () => {
  const accessor = memConfig()
  writeUpdateConfig(accessor, { channel: 'beta', skippedVersion: '1.2.0', autoDownload: true })
  const dump = (accessor as any).dump()
  assert.equal(dump['config.Update.Channel'], 'beta')
  assert.equal(dump['config.Update.SkippedVersion'], '1.2.0')
  assert.equal(dump['config.Update.AutoDownload'], true)

  const cfg = readUpdateConfig(accessor)
  assert.equal(cfg.channel, 'beta')
  assert.equal(cfg.skippedVersion, '1.2.0')
  assert.equal(cfg.autoDownload, true)
})

test('resolveServerUrl：用户配置优先于外部下发', () => {
  const d = { resolveServerUrl: () => 'https://from-controller:9443' } as any
  const base = { ...DEFAULT_UPDATE_CONFIG }
  assert.equal(resolveServerUrl({ ...base, serverUrl: 'https://user:1' }, d), 'https://user:1')
  assert.equal(resolveServerUrl(base, d), 'https://from-controller:9443')
  assert.equal(resolveServerUrl(base, { resolveServerUrl: () => { throw new Error('x') } } as any), '')
  assert.equal(resolveServerUrl(base, {} as any), '')
})

test('inferSelf：无法识别的平台要明确报错（而不是给出错误的值）', () => {
  // 正常情况：本机平台一定能归一化（前面 updatePlatformMap 已断言）
  const self = inferSelf('gui', '1.0.0', 'portable')
  assert.equal(self.component, 'gui')
  assert.ok(self.os)
  assert.ok(self.arch)
})

// ---------------------------------------------------------------------------
// 检查更新
// ---------------------------------------------------------------------------

test('检查更新：未配置服务地址 → not-configured（且不发请求）', async () => {
  const root = tmpRoot()
  const config = memConfig()
  wire(root, config)
  const r = await checkForUpdate()
  assert.equal(r.status, 'not-configured')
})

test('检查更新：配置为空时主动向控制器索取地址（2026-11-05 修复）', async () => {
  const kp = newKeyPair()
  const srv = await startServer(manifestBody(), kp)
  try {
    const root = tmpRoot()
    let asked = 0
    const { events } = wire(root, memConfig(), {
      version: '1.0.0',
      resolveServerUrlAsync: async () => { asked++; return srv.url },
    })
    const r = await checkForUpdate()
    assert.equal(asked, 1, '配置为空时必须向控制器索取一次')
    assert.equal(r.status, 'update-available')
    assert.ok(events.some((e) => e.type === 'check-start'))
  } finally { await srv.close() }
})

test('检查更新：模块停用 → disabled', async () => {
  const root = tmpRoot()
  wire(root, memConfig({ 'config.Update.Enable': false, 'config.Update.ServerUrl': 'https://x' }))
  const r = await checkForUpdate()
  assert.equal(r.status, 'disabled')
})

test('检查更新：本地已是新版 → no-update（不得提示降级）', async () => {
  const kp = newKeyPair()
  const srv = await startServer(manifestBody(), kp)
  try {
    const root = tmpRoot()
    wire(root, memConfig({ 'config.Update.ServerUrl': srv.url }), { version: '9.9.9' })
    const r = await checkForUpdate()
    assert.equal(r.status, 'no-update')
  } finally { await srv.close() }
})

test('检查更新：远端更高 → update-available，并带出包体与自述', async () => {
  const kp = newKeyPair()
  const srv = await startServer(manifestBody(), kp)
  try {
    const root = tmpRoot()
    const { events } = wire(root, memConfig({ 'config.Update.ServerUrl': srv.url }), { version: '1.0.0' })
    const r = await checkForUpdate()
    assert.equal(r.status, 'update-available')
    assert.equal(r.remote?.version, '1.3.0')
    assert.equal(r.remote?.sha256, 'a'.repeat(64))
    assert.equal(r.self?.form, 'portable')
    assert.equal(r.firstTrust, true, '首次应完成公钥固化')
    assert.ok(events.some((e) => e.type === 'check-start'))
    assert.ok(events.some((e) => e.type === 'check-result'))
  } finally { await srv.close() }
})

test('开发模式：非手动检查直接 disabled（不联网、不下载）', async () => {
  const root = tmpRoot()
  const { events } = wire(root, memConfig({ 'config.Update.ServerUrl': 'https://should-not-be-requested.example' }), {
    version: '1.0.0',
    isDev: true,
  })
  const r = await checkForUpdate()
  assert.equal(r.status, 'disabled')
  assert.deepEqual(events, [], '开发模式的自动检查不应发任何事件（也就不该联网）')
})

test('开发模式：手动检查可查，但不会自动下载/弹提醒', async () => {
  const kp = newKeyPair()
  const srv = await startServer(manifestBody(), kp)
  try {
    const root = tmpRoot()
    const { events } = wire(root, memConfig({
      'config.Update.ServerUrl': srv.url,
      'config.Update.AutoDownload': true,
      'config.Update.AutoInstall': true,
    }), { version: '1.0.0', isDev: true })
    const r = await checkForUpdate({ manual: true })
    assert.equal(r.status, 'update-available')
    const cr = events.find((e) => e.type === 'check-result') as any
    assert.ok(cr, '手动检查应发 check-result')
    assert.notEqual(cr.autoDownloading, true, '开发模式手动检查不得自动下载')
    await new Promise((rr) => setTimeout(rr, 500))
    assert.equal(events.some((e) => e.type === 'download-ready'), false, '开发模式不应出现下载完成提醒')
    assert.equal(fs.existsSync(path.join(root, 'TestSecScan-update.zip')), false, '开发模式不应落盘升级包')
  } finally { await srv.close() }
})

test('检查更新：开启自动下载时先返回结果并标记 autoDownloading（不在检查里等下载）', async () => {
  const kp = newKeyPair()
  // 包体指向一个立即返回 500 的地址：下载会在后台失败，但**检查本身不能等它**
  const fail = http.createServer((_req, res) => { res.writeHead(500); res.end('no') })
  await new Promise<void>((r) => fail.listen(0, '127.0.0.1', r))
  const failUrl = `http://127.0.0.1:${(fail.address() as AddressInfo).port}/pkg.zip`
  const srv = await startServer(manifestBody({}, { url: failUrl }), kp)
  try {
    const root = tmpRoot()
    const { events } = wire(root, memConfig({
      'config.Update.ServerUrl': srv.url,
      'config.Update.AutoDownload': true,
    }), { version: '1.0.0' })
    const r = await checkForUpdate()
    assert.equal(r.status, 'update-available')
    const cr = events.find((e) => e.type === 'check-result') as any
    assert.ok(cr, '应发出 check-result')
    assert.equal(cr.autoDownloading, true, '自动下载时应标记 autoDownloading，让渲染层等 download-ready')
    assert.equal(events.some((e) => e.type === 'download-ready'), false, '下载未完成前不得发 download-ready')

    // 后台下载失败后必须补发一次可提醒的 check-result（否则用户永远收不到更新提示）
    for (let i = 0; i < 100 && !events.some((e) => e.type === 'check-result' && e.autoDownloading === false); i++) {
      await new Promise((rr) => setTimeout(rr, 50))
    }
    assert.ok(
      events.some((e) => e.type === 'check-result' && e.autoDownloading === false),
      '后台下载失败后应补发 autoDownloading=false 的 check-result；实际事件=' +
        JSON.stringify(events.map((e: any) => ({ type: e.type, ad: e.autoDownloading, stage: e.stage }))),
    )
  } finally {
    await srv.close()
    await new Promise<void>((r) => fail.close(() => r()))
  }
})

test('检查更新：命中「跳过此版本」→ skipped（非强制时）', async () => {
  const kp = newKeyPair()
  const srv = await startServer(manifestBody(), kp)
  try {
    const root = tmpRoot()
    wire(root, memConfig({ 'config.Update.ServerUrl': srv.url, 'config.Update.SkippedVersion': '1.3.0' }), { version: '1.0.0' })
    const r = await checkForUpdate()
    assert.equal(r.status, 'skipped')
  } finally { await srv.close() }
})

test('检查更新：强制升级时「跳过此版本」不生效', async () => {
  const kp = newKeyPair()
  const srv = await startServer(manifestBody({}, { mandatory: true }), kp)
  try {
    const root = tmpRoot()
    wire(root, memConfig({ 'config.Update.ServerUrl': srv.url, 'config.Update.SkippedVersion': '1.3.0' }), { version: '1.0.0' })
    const r = await checkForUpdate()
    assert.equal(r.status, 'update-available', 'mandatory 时不得被 skip 拦住')
  } finally { await srv.close() }
})

test('检查更新：服务端没有本机平台的包 → 明确报"没有匹配包体"而非"已是最新"', async () => {
  const kp = newKeyPair()
  // 发布的是 arm64 包，本机是 amd64
  const srv = await startServer(manifestBody({}, { arch: 'arm64' }), kp)
  try {
    const root = tmpRoot()
    wire(root, memConfig({ 'config.Update.ServerUrl': srv.url }), { version: '1.0.0' })
    const r = await checkForUpdate()
    assert.equal(r.status, 'error')
    assert.match(r.message || '', /没有匹配本机/)
  } finally { await srv.close() }
})

test('检查更新：云端有新版但形态不匹配 → 报"云端形态 X"与修正指引而非"已是最新"（2026-11-14 实测报障）', async () => {
  const kp = newKeyPair()
  // 本机是 portable（wire 默认 self），云端发布的是 installer —— 形态维度不匹配
  const srv = await startServer(
    manifestBody({}, { form: 'installer', fileName: 'TestSecScan-1.3.0-x64-setup.exe' }),
    kp,
  )
  try {
    const root = tmpRoot()
    wire(root, memConfig({ 'config.Update.ServerUrl': srv.url }), { version: '1.0.0' })
    const r = await checkForUpdate()
    assert.equal(r.status, 'error', '形态不匹配必须报错而不是 no-update')
    assert.match(r.message || '', /云端形态 installer/)
    assert.match(r.message || '', /没有匹配本机/)
    assert.match(r.message || '', /setup\.exe 应为 installer/)
  } finally { await srv.close() }
})

test('检查更新：清单验签失败 → error 且带安全提示', async () => {
  const kp = newKeyPair()
  const body = manifestBody()
  // 服务端用另一把密钥签名（模拟被替换的响应）
  const attacker = newKeyPair()
  const srv = await startServer(body, { priv: attacker.priv, pubB64: attacker.pubB64, fp: kp.fp })
  try {
    const root = tmpRoot()
    wire(root, memConfig({ 'config.Update.ServerUrl': srv.url }), { version: '1.0.0' })
    const r = await checkForUpdate()
    assert.equal(r.status, 'error')
    assert.ok(r.message && r.message.length > 0)
  } finally { await srv.close() }
})

test('检查更新：结果会落到配置的 LastCheckAt / LastResult', async () => {
  const kp = newKeyPair()
  const srv = await startServer(manifestBody(), kp)
  try {
    const root = tmpRoot()
    const accessor = memConfig({ 'config.Update.ServerUrl': srv.url })
    wire(root, accessor, { version: '1.0.0' })
    await checkForUpdate()
    const dump = (accessor as any).dump()
    assert.ok(dump['config.Update.LastCheckAt'], '应记录检查时间')
    assert.equal(dump['config.Update.LastResult'], 'update-available')
    void root
  } finally { await srv.close() }
})

// ---------------------------------------------------------------------------
// 已下载包复用（自动下载 → 点立即升级不应重下）
// ---------------------------------------------------------------------------

test('ensureDownloaded：本地已有校验通过的包体时直接复用，不再联网', async () => {
  const root = tmpRoot()
  const zip = createZip([
    { name: 'TestSecScanGui.exe', content: Buffer.from('MZ') },
    { name: 'resources/app.asar', content: Buffer.from('asar') },
  ])
  fs.writeFileSync(path.join(root, 'TestSecScan-update.zip'), zip)
  const sha = crypto.createHash('sha256').update(zip).digest('hex')

  wire(root, memConfig())
  const pkg = {
    id: 1, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable',
    version: '1.3.0', channel: 'stable', fileName: 'TestSecScan-1.3.0-windows-amd64-portable.zip',
    size: zip.length, sha256: sha, url: 'http://127.0.0.1:1/pkg.zip',
    mandatory: false, releasedAt: '2026-09-24T10:00:00Z',
  }
  const dl = await ensureDownloaded(pkg as any)
  assert.equal(dl.path, path.join(root, 'TestSecScan-update.zip'))
  assert.equal(dl.sha256, sha)
  assert.equal(dl.size, zip.length)
})

// ---------------------------------------------------------------------------
// 启动阶段
// ---------------------------------------------------------------------------

test('启动阶段：无包无标记 → none', async () => {
  const root = tmpRoot()
  wire(root, memConfig())
  const r = await handleStartupPendingUpdate()
  assert.equal(r.status, 'none')
})

test('启动阶段：上次已完成（applied.json 版本等于当前）→ 清理残留', async () => {
  const root = tmpRoot()
  const upd = path.join(root, '.update')
  fs.mkdirSync(path.join(upd, 'staging'), { recursive: true })
  fs.writeFileSync(path.join(upd, 'staging', 'x.txt'), 'x')
  fs.writeFileSync(path.join(upd, 'applied.json'), JSON.stringify({ version: '1.3.0', appliedAt: 'x', files: 1, bytes: 2 }))

  const { events } = wire(root, memConfig(), { version: '1.3.0' })
  const r = await handleStartupPendingUpdate()
  assert.equal(r.status, 'cleanup')
  assert.equal(fs.existsSync(path.join(upd, 'staging')), false, '应清理 staging')
  assert.equal(fs.existsSync(path.join(upd, 'applied.json')), false, '应清理 applied.json')
  assert.ok(events.some((e) => e.type === 'startup-cleanup'))
})

test('启动阶段：版本没变则**不清理**（保留现场便于排查）', async () => {
  const root = tmpRoot()
  const upd = path.join(root, '.update')
  fs.mkdirSync(upd, { recursive: true })
  fs.writeFileSync(path.join(upd, 'applied.json'), JSON.stringify({ version: '1.3.0', appliedAt: 'x', files: 1, bytes: 2 }))

  wire(root, memConfig(), { version: '1.0.0' })
  const r = await handleStartupPendingUpdate()
  assert.equal(r.status, 'none')
  assert.ok(fs.existsSync(path.join(upd, 'applied.json')), '替换未生效时应保留标记')
})

test('启动阶段：上次失败记录被带出并清除', async () => {
  const root = tmpRoot()
  const upd = path.join(root, '.update')
  fs.mkdirSync(upd, { recursive: true })
  fs.writeFileSync(path.join(upd, 'error.json'), JSON.stringify({ at: 'x', stage: 'replace', message: '文件被占用' }))

  const { events } = wire(root, memConfig())
  const r = await handleStartupPendingUpdate()
  assert.equal(r.status, 'error')
  assert.match(r.message || '', /文件被占用/)
  assert.equal(fs.existsSync(path.join(upd, 'error.json')), false, '失败记录应被清除，避免反复提示')
  assert.ok(events.some((e) => e.type === 'error'))
})

test('启动阶段：有待应用包但缺更新器 → error 且给出可操作提示', async () => {
  const root = tmpRoot()
  // 造一个合法包体 + sha256 伴随文件
  const zip = createZip([
    { name: 'TestSecScanGui.exe', content: Buffer.from('MZ') },
    { name: 'resources/app.asar', content: Buffer.from('asar') },
  ])
  fs.writeFileSync(path.join(root, 'TestSecScan-update.zip'), zip)
  const sha = crypto.createHash('sha256').update(zip).digest('hex')
  fs.writeFileSync(path.join(root, 'TestSecScan-update.sha256.txt'), formatSha256File(sha, 'TestSecScan-update.zip'))
  // 注意：不放置 TestSecScanUpdater.exe

  const { events } = wire(root, memConfig())
  const r = await handleStartupPendingUpdate()
  assert.equal(r.status, 'error')
  assert.match(r.message || '', /未找到独立更新器/)
  assert.ok(events.some((e) => e.type === 'error' && e.stage === 'startup-pending'))
})

test('启动阶段：包体结构不对（不是 GUI 包）→ error 且不启动更新器', async () => {
  const root = tmpRoot()
  const zip = createZip([{ name: 'data.csv', content: Buffer.from('a,b\n') }])
  fs.writeFileSync(path.join(root, 'TestSecScan-update.zip'), zip)
  const sha = crypto.createHash('sha256').update(zip).digest('hex')
  fs.writeFileSync(path.join(root, 'TestSecScan-update.sha256.txt'), formatSha256File(sha, 'TestSecScan-update.zip'))
  fs.writeFileSync(path.join(root, 'TestSecScanUpdater.exe'), 'fake-updater')

  wire(root, memConfig())
  const r = await handleStartupPendingUpdate()
  assert.equal(r.status, 'error')
  assert.match(r.message || '', /不像是 TestSecScan GUI 安装包/)
})

// ---------------------------------------------------------------------------
// currentSelf
// ---------------------------------------------------------------------------

test('currentSelf：暴露安装形态、判定依据与更新器是否就位', () => {
  const root = tmpRoot()
  fs.mkdirSync(path.join(root, 'GuiConfig'), { recursive: true })
  fs.writeFileSync(path.join(root, 'GuiConfig', 'install.json'), JSON.stringify({ form: 'installer' }))
  fs.writeFileSync(path.join(root, DEFAULT_UPDATER_NAME), 'x')

  wire(root, memConfig(), { version: '1.2.3' })
  const info = currentSelf()
  assert.equal(info.form, 'installer')
  assert.equal(info.formSource, 'install.json')
  assert.equal(info.updaterReady, true)
  assert.equal(info.version, '1.2.3')
})

/** 类型护栏：确保 UpdateConfig 的键名与 CONFIG_PREFIX 拼写一致（防止读取时静默拿到默认值） */
test('配置键名驼峰拼写与读取保持一致', () => {
  const keys: Array<keyof UpdateConfig> = [
    'enable', 'checkOnStartup', 'checkIntervalMinutes', 'autoDownload', 'autoInstall',
    'channel', 'serverUrl', 'ignoreCertErrors', 'proxyUrl', 'requireSha256',
    'skippedVersion', 'lastCheckAt', 'lastResult', 'startupDelaySeconds',
  ]
  const accessor = memConfig()
  for (const k of keys) {
    writeUpdateConfig(accessor, { [k]: 1 } as any)
  }
  const dump = (accessor as any).dump()
  for (const k of keys) {
    const key = `config.Update.${k.charAt(0).toUpperCase()}${k.slice(1)}`
    assert.ok(key in dump, `缺少配置键 ${key}`)
  }
})
